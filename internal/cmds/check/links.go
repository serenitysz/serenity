package check

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
)

const (
	editorEnv  = "SERENITY_EDITOR"
	editorList = "vscode, cursor, zed, idea"
)

const fileScheme = "file://"

// linkStyle is how a link to a line of a file is written: prefix, path, line, column.
type linkStyle struct {
	prefix string
	// line and column come before each number. The link is only to the file when line is empty.
	line   string
	column string
	// drive comes before a path that starts with a Windows drive letter.
	drive string
	// hostname: the prefix ends with the name of this machine. A terminal needs it to tell the
	// files of an SSH session from its own.
	hostname bool
}

// resolveLinks sets the links of the outputs that people read in a terminal. The variables are
// checked for every run, so a typo in them is found before it matters.
func resolveLinks(outs []*output) error {
	override := os.Getenv(render.HyperlinksEnv)
	if override != "" && override != "0" && override != "1" {
		return exception.WithHint(
			exception.CommandError("unknown value %q in %s", override, render.HyperlinksEnv),
			"use 0 or 1, or unset it to detect the terminal",
		)
	}

	style, err := newLinkStyle()
	if err != nil || override == "0" {
		return err // @serenity-ignore no-unwrapped-errors: built by the exception constructors
	}

	for _, o := range outs {
		if o.file != nil || o.spec.format != formatPretty && o.spec.format != formatConcise {
			continue
		}

		if stream, ok := o.w.(*os.File); override == "1" ||
			ok && render.IsTerminal(stream) && render.SupportsHyperlinks(os.Getenv) {
			o.links = style
		}
	}

	return nil
}

// FileLinks returns a function that links a text to a position in a file, if the screen shows links. A
// mistake in a variable, which serenity check tells, leaves the text as it is.
func FileLinks(s render.Screen) func(text, path string, line, column int) string {
	var l links

	if s.ShowsLinks() {
		l.style, _ = newLinkStyle()
		l.base, _ = os.Getwd()
	}

	return func(text, path string, line, column int) string {
		return string(l.close(append(l.openPath(nil, path, line, column), text...)))
	}
}

func newLinkStyle() (*linkStyle, error) {
	style, err := resolveLinkStyle(os.Getenv)

	if err == nil && style.hostname && runtime.GOOS != "windows" {
		// Without a name, the link is to this machine.
		host, _ := os.Hostname()
		style.prefix = string(appendURIPath([]byte(style.prefix), host))
	}

	return style, err
}

func resolveLinkStyle(getenv func(string) string) (*linkStyle, error) {
	switch editor := strings.ToLower(strings.TrimSpace(getenv(editorEnv))); editor {
	case "vscode", "cursor", "zed":
		return &linkStyle{prefix: editor + "://file", line: ":", column: ":", drive: "/"}, nil
	case "idea":
		return &linkStyle{prefix: "idea://open?file=", line: "&line=", column: "&column="}, nil
	case "":
	default:
		return nil, exception.WithHint(
			exception.CommandError("unknown editor %q in %s", editor, editorEnv),
			"use one of: "+editorList,
		)
	}

	// There is no standard way to link to a line. The terminals of the editors open the file in
	// them, and they made path:line:column clickable without a link, so they keep the position.
	switch getenv("TERM_PROGRAM") {
	case "vscode":
		// It takes a hostname for a network share.
		return &linkStyle{prefix: fileScheme, line: "#", column: ":", drive: "/"}, nil
	case "zed", "Orca":
		return &linkStyle{prefix: fileScheme, line: ":", column: ":", drive: "/", hostname: true}, nil
	default:
		return &linkStyle{prefix: fileScheme, drive: "/", hostname: true}, nil
	}
}

// links appends the hyperlinks of one goroutine. The zero value appends none.
type links struct {
	style *linkStyle
	base  string // of relative paths
	path  string
	start []byte // the link to path, up to the line
}

// openPath starts a link to a line of path. Issues come sorted by path, so each file's link is
// built once.
func (l *links) openPath(buf []byte, path string, line, column int) []byte {
	if l.style == nil {
		return buf
	}

	if len(l.start) == 0 || path != l.path {
		l.path = path
		l.start = l.style.appendPath(append(l.start[:0], render.LinkStart...), l.base, path)
	}

	buf = append(buf, l.start...)

	if l.style.line != "" {
		buf = append(buf, l.style.line...)
		buf = strconv.AppendInt(buf, int64(line), 10)
		buf = append(buf, l.style.column...)
		buf = strconv.AppendInt(buf, int64(column), 10)
	}

	return append(buf, render.LinkEnd...)
}

// openRule starts a link to the documentation of a rule.
func (l *links) openRule(buf []byte, rule *ruleOutput) []byte {
	if l.style == nil {
		return buf
	}

	buf = append(buf, render.LinkStart...)
	buf = append(buf, rule.docs...)

	return append(buf, render.LinkEnd...)
}

func (l *links) close(buf []byte) []byte {
	if l.style == nil {
		return buf
	}

	return append(buf, render.LinkClose...)
}

func (s *linkStyle) appendPath(buf []byte, base, path string) []byte {
	if path = filepath.ToSlash(path); !strings.HasPrefix(path, "/") && !hasDrive(path) {
		path = filepath.ToSlash(filepath.Join(base, path))
	}

	// The server of a Windows share takes the place of the hostname.
	if share, ok := strings.CutPrefix(path, "//"); ok && strings.HasPrefix(s.prefix, fileScheme) {
		return appendURIPath(append(buf, fileScheme...), share)
	}

	buf = append(buf, s.prefix...)

	if hasDrive(path) {
		buf = append(buf, s.drive...)
		buf = append(buf, path[:len("C:")]...)
		path = path[len("C:"):]
	}

	return appendURIPath(buf, path)
}

// hasDrive reports whether path, with slashes, starts with a Windows drive letter.
func hasDrive(path string) bool {
	return len(path) > 1 && path[1] == ':' && path[0] != '/'
}

// appendURIPath percent-encodes every byte that could mean something else in a URI, in its path
// or its query, or in the terminal. That includes the colon, which starts the line.
func appendURIPath(buf []byte, path string) []byte {
	const (
		hexDigits = "0123456789ABCDEF"
		base      = len(hexDigits)
	)

	for i := range len(path) {
		switch c := path[i]; {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9',
			c == '/', c == '-', c == '.', c == '_', c == '~':
			buf = append(buf, c)
		default:
			buf = append(buf, '%', hexDigits[c/byte(base)], hexDigits[c%byte(base)])
		}
	}

	return buf
}
