package check

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"math/bits"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

// jsonSchemaVersion is the version of the `--format json` document. Bump it only for
// changes that break readers; adding fields keeps the version.
const jsonSchemaVersion = 1

// maxSourceBytes caps the `source` field. Longer lines (generated tables, minified data)
// are left out so one line cannot flood the output.
const maxSourceBytes = 1024

const sarifSchemaURI = "https://json.schemastore.org/sarif-2.1.0.json"

// ---- concise ----

// conciseFormat prints one `path:line:col: severity rule: message` line per unfixed issue.
func conciseFormat(r *report, style *linkStyle) format {
	return format{issues: func(*sourceFiles) issueAppender {
		paths := relPaths{base: r.cwd}
		link := links{style: style, base: r.cwd}

		return func(c *chunk, issue *rules.Issue) {
			if issue.WasFixed() {
				return
			}

			start, _ := issueSpan(issue)
			rule := ruleOut(issue.ID)

			from := len(c.buf)
			buf := link.openPath(c.buf, issue.Path, int(issue.Line), start)
			buf = append(buf, paths.of(issue.Path)...)
			buf = append(buf, ':')
			buf = strconv.AppendUint(buf, uint64(issue.Line), 10)
			buf = append(buf, ':')
			buf = strconv.AppendInt(buf, int64(start), 10)
			buf = link.close(buf)
			buf = append(buf, ": "...)
			buf = append(buf, issue.Severity.Name()...)
			buf = append(buf, ' ')
			buf = link.openRule(buf, rule)
			buf = append(buf, rule.name...)
			buf = link.close(buf)
			buf = append(buf, ": "...)
			buf = rules.AppendMessage(buf, issue)
			flattenLineBreaks(buf[from:]) // a name of a file can have some too

			switch {
			case issue.RequiresUnsafeFix():
				buf = append(buf, " [unsafe fix]"...)
			case issue.IsFixable():
				buf = append(buf, " [fixable]"...)
			}

			c.buf = append(buf, '\n')
		}
	}}
}

// flattenLineBreaks turns line breaks into spaces, so one issue stays on one line.
func flattenLineBreaks(b []byte) {
	for i, c := range b {
		if c == '\n' || c == '\r' {
			b[i] = ' '
		}
	}
}

// ---- github ----

// githubFormat prints a GitHub Actions workflow command per unfixed issue, which GitHub
// shows as an annotation on the changed file.
func githubFormat(r *report) format {
	return format{issues: func(*sourceFiles) issueAppender {
		paths := relPaths{base: r.base}
		var msg []byte

		return func(c *chunk, issue *rules.Issue) {
			if issue.WasFixed() {
				return
			}

			start, end := issueSpan(issue)

			buf := append(c.buf, "::"...)
			buf = append(buf, githubLevel(issue.Severity)...)
			buf = append(buf, " file="...)
			buf = appendGitHubProperty(buf, paths.of(issue.Path))
			buf = append(buf, ",line="...)
			buf = strconv.AppendUint(buf, uint64(issue.Line), 10)
			buf = append(buf, ",col="...)
			buf = strconv.AppendInt(buf, int64(start), 10)

			if end > 0 {
				buf = append(buf, ",endColumn="...)
				buf = strconv.AppendInt(buf, int64(end), 10)
			}

			buf = append(buf, ",title=serenity%3A "...)
			buf = appendGitHubProperty(buf, ruleOut(issue.ID).name)
			buf = append(buf, "::"...)

			msg = rules.AppendMessage(msg[:0], issue)
			buf = appendGitHubData(buf, unsafe.String(unsafe.SliceData(msg), len(msg)))

			if issue.IsFixable() {
				buf = append(buf, fixHint(issue)...)
			}

			c.buf = append(buf, '\n')
		}
	}}
}

// maxAnnotations is how many annotations of each level GitHub shows for a step.
const maxAnnotations = 10

// annotationsFormat is githubFormat for the log that people read: only what GitHub shows, after the
// report and in a group that starts closed.
func annotationsFormat(r *report) format {
	var kept []byte

	left := map[byte]int{'e': maxAnnotations, 'w': maxAnnotations, 'n': maxAnnotations}
	f := githubFormat(r)

	f.complete = func(c *chunk) {
		for line := range bytes.Lines(c.buf) {
			if level := line[len("::")]; left[level] > 0 {
				left[level]--
				kept = append(kept, line...)
			}
		}

		c.buf = c.buf[:0]
	}

	f.close = func(buf []byte) []byte {
		if len(kept) == 0 {
			return buf
		}

		return slices.Concat(buf, []byte("::group::Annotations\n"), kept, []byte("::endgroup::\n"))
	}

	return f
}

func githubLevel(s rules.Severity) string {
	switch s {
	case rules.SeverityError:
		return "error"
	case rules.SeverityInfo:
		return "notice"
	default:
		return "warning"
	}
}

func fixHint(issue *rules.Issue) string {
	if issue.RequiresUnsafeFix() {
		return " (fix with serenity check --write --unsafe)"
	}

	return " (fix with serenity check --write)"
}

func appendGitHubData(buf []byte, s string) []byte {
	for {
		i := strings.IndexAny(s, "%\r\n")
		if i < 0 {
			return append(buf, s...)
		}

		buf = append(buf, s[:i]...)

		switch s[i] {
		case '%':
			buf = append(buf, "%25"...)
		case '\r':
			buf = append(buf, "%0D"...)
		default:
			buf = append(buf, "%0A"...)
		}

		s = s[i+1:]
	}
}

func appendGitHubProperty(buf []byte, s string) []byte {
	for {
		i := strings.IndexAny(s, "%\r\n:,")
		if i < 0 {
			return append(buf, s...)
		}

		buf = append(buf, s[:i]...)

		switch s[i] {
		case '%':
			buf = append(buf, "%25"...)
		case '\r':
			buf = append(buf, "%0D"...)
		case '\n':
			buf = append(buf, "%0A"...)
		case ':':
			buf = append(buf, "%3A"...)
		default:
			buf = append(buf, "%2C"...)
		}

		s = s[i+1:]
	}
}

// ---- json ----

// jsonFormat is one document: every diagnostic, one per line, sorted, and then a summary.
func jsonFormat(r *report) format {
	return format{
		separated: true,
		open: func(buf []byte) []byte {
			buf = append(buf, `{"version":`...)
			buf = strconv.AppendInt(buf, jsonSchemaVersion, 10)
			buf = append(buf, `,"serenity":`...)
			buf = appendJSONString(buf, version.Version)

			return append(buf, `,"diagnostics":[`...)
		},
		issues: func(src *sourceFiles) issueAppender {
			d := jsonDiagnostics{sources: src, paths: relPaths{base: r.cwd}}

			return func(c *chunk, issue *rules.Issue) { c.buf = d.append(append(c.buf, ",\n"...), issue) }
		},
		close: func(buf []byte) []byte {
			if r.total > 0 {
				buf = append(buf, '\n')
			}

			buf = append(buf, `],"summary":{"total":`...)
			buf = strconv.AppendInt(buf, int64(r.total), 10)
			buf = appendJSONIntField(buf, "errors", r.errors)
			buf = appendJSONIntField(buf, "warnings", r.warnings)
			buf = appendJSONIntField(buf, "infos", r.infos)
			buf = appendJSONIntField(buf, "fixable", r.fixables)
			buf = appendJSONIntField(buf, "unsafeFixable", r.unsafeFixables)
			buf = appendJSONIntField(buf, "fixed", r.fixed)

			if r.fixPasses > 0 {
				buf = appendJSONIntField(buf, "fixPasses", r.fixPasses)
			}

			if n, ok := r.suppressedTotal(); ok {
				buf = appendJSONIntField(buf, "suppressed", n)
			}

			buf = append(buf, `,"failOn":`...)
			buf = appendJSONString(buf, r.failOn.String())
			buf = append(buf, `,"failed":`...)
			buf = strconv.AppendBool(buf, r.failed() || r.unchecked != nil)
			buf = append(buf, `,"limitReached":`...)
			buf = strconv.AppendBool(buf, r.limitReached)

			if r.changes != nil {
				buf = r.appendJSONChanges(buf)
			}

			if buf = append(buf, '}'); r.unchecked != nil {
				buf = appendJSONError(buf, r.unchecked)
			}

			return append(buf, "}\n"...)
		},
	}
}

func (r *report) appendJSONChanges(buf []byte) []byte {
	buf = appendJSONString(append(buf, `,"changes":{"since":`...), r.changes.Since)
	buf = appendJSONString(append(buf, `,"commit":`...), r.changes.Commit)

	if r.changes.Staged {
		buf = append(buf, `,"staged":true`...)
	}

	if !r.limitReached { // it did not look at them all
		buf = appendJSONIntField(buf, "files", r.changedFiles)
	}

	return append(buf, '}')
}

// jsonDiagnostics appends diagnostics, keeping what consecutive ones share: the path, the source
// line and a message buffer.
type jsonDiagnostics struct {
	sources *sourceFiles
	paths   relPaths
	msg     []byte

	path     string // whose JSON is in jsonPath
	jsonPath []byte

	line   int    // of path, whose JSON is in source; 0 for none
	source []byte // empty when the line is left out
}

func (d *jsonDiagnostics) append(buf []byte, issue *rules.Issue) []byte {
	rule := ruleOut(issue.ID)
	start, end := issueSpan(issue)

	if issue.Path != d.path || d.jsonPath == nil {
		d.path, d.line = issue.Path, 0
		d.jsonPath = appendJSONString(append(d.jsonPath[:0], `","path":`...), d.paths.of(issue.Path))
		d.jsonPath = append(d.jsonPath, `,"line":`...)
	}

	buf = append(buf, rule.jsonStart...)
	buf = strconv.AppendUint(buf, uint64(issue.ID), 10)
	buf = append(buf, `,"severity":"`...)
	buf = append(buf, issue.Severity.Name()...)
	buf = append(buf, d.jsonPath...)
	buf = strconv.AppendUint(buf, uint64(issue.Line), 10)
	buf = append(buf, `,"column":`...)
	buf = strconv.AppendInt(buf, int64(start), 10)

	if end > 0 {
		buf = append(buf, `,"endColumn":`...)
		buf = strconv.AppendInt(buf, int64(end), 10)
	}

	d.msg = rules.AppendMessage(d.msg[:0], issue)
	buf = append(buf, `,"message":`...)
	buf = appendJSONString(buf, unsafe.String(unsafe.SliceData(d.msg), len(d.msg)))
	buf = append(buf, `,"fix":"`...)
	buf = append(buf, fixState(issue)...)
	buf = append(buf, `","docs":`...)
	buf = append(buf, rule.jsonDocs...)

	// A fixed issue describes code that is gone, so it has no source line.
	if !issue.WasFixed() {
		buf = append(buf, d.sourceField(int(issue.Line))...)
		if edits := d.sources.fixEdits(issue); len(edits) > 0 {
			buf = d.sources.appendEdits(buf, edits)
		}
	}

	return append(buf, '}')
}

// sourceField returns the field with a line of the file at path, or nothing when the line
// cannot be read or is too long.
func (d *jsonDiagnostics) sourceField(n int) []byte {
	if n != d.line {
		d.line, d.source = n, d.source[:0]

		if text := d.sources.from(d.path, n); text != "" {
			if line, _ := cutLine(text); len(line) <= maxSourceBytes {
				d.source = appendJSONString(append(d.source, `,"source":`...), line)
			}
		}
	}

	return d.source
}

// WriteJSONError writes the document a failed run leaves on stdout, so a reader that
// expects JSON always gets JSON.
func WriteJSONError(w io.Writer, err error) error {
	buf := make([]byte, 0, jsonErrorDocumentSize)

	buf = append(buf, `{"version":`...)
	buf = strconv.AppendInt(buf, jsonSchemaVersion, 10)
	buf = append(buf, `,"serenity":`...)
	buf = appendJSONString(buf, version.Version)
	buf = append(appendJSONError(buf, err), "}\n"...)

	if _, err := w.Write(buf); err != nil {
		return exception.InternalError("could not write the error document: %w", err)
	}

	return nil
}

// JSONError returns what the field "error" of a document has.
func JSONError(err error) json.RawMessage { return appendJSONError(nil, err)[len(`,"error":`):] }

// appendJSONError appends the field that says what went wrong.
func appendJSONError(buf []byte, err error) []byte {
	buf = append(buf, `,"error":{"kind":`...)
	buf = appendJSONString(buf, exception.Kind(err))
	buf = append(buf, `,"message":`...)
	// The first line says it all: the others are the problems, which have a list of their own.
	message, _, _ := strings.Cut(exception.Message(err), "\n  ")
	buf = appendJSONString(buf, message)

	if hint := exception.Hint(err); hint != "" {
		buf = append(buf, `,"hint":`...)
		buf = appendJSONString(buf, hint)
	}

	if problems := exception.Problems(err); problems != nil {
		data, _ := json.Marshal(problems) // text and numbers always can be
		buf = append(append(buf, `,"problems":`...), data...)
	}

	return append(buf, '}')
}

func appendJSONIntField(buf []byte, key string, v int) []byte {
	buf = append(buf, ',', '"')
	buf = append(buf, key...)
	buf = append(buf, '"', ':')

	return strconv.AppendInt(buf, int64(v), 10)
}

const hexDigits = "0123456789abcdef"

const (
	swarLo = 0x0101010101010101
	swarHi = 0x8080808080808080
	// swarWidth is how many bytes one SWAR step tests: the bytes of a uint64.
	swarWidth = 8
	// firstPrintable is the lowest byte JSON takes unescaped; those below are control characters.
	firstPrintable = 0x20
	// A \u00XX escape writes a byte as two hex digits, one per nibble.
	nibbleBits = 4
	nibbleMask = 0xF
)

// Starting capacities, large enough that the documents rarely grow.
const (
	jsonErrorDocumentSize  = 256
	sarifErrorDocumentSize = 512
	// typicalReportedRules is how many distinct rules a run usually reports.
	typicalReportedRules = 16
)

// specialJSONBytes marks the bytes of x that are not plain JSON text: control characters,
// quotes, backslashes and anything past ASCII. The lowest bit set belongs to the first one; the
// bits above it may not be exact. It tests the 8 bytes at once (SWAR).
func specialJSONBytes(x uint64) uint64 {
	ctrl := (x - swarLo*firstPrintable) & ^x
	q := x ^ (swarLo * '"')
	quote := (q - swarLo) & ^q
	b := x ^ (swarLo * '\\')
	backslash := (b - swarLo) & ^b

	return (ctrl | quote | backslash | x) & swarHi
}

// appendEscapedASCII appends the JSON escape of an ASCII byte that cannot appear as is.
func appendEscapedASCII(buf []byte, c byte) []byte {
	switch c {
	case '"', '\\':
		return append(buf, '\\', c)
	case '\n':
		return append(buf, '\\', 'n')
	case '\r':
		return append(buf, '\\', 'r')
	case '\t':
		return append(buf, '\\', 't')
	default:
		return append(buf, '\\', 'u', '0', '0', hexDigits[c>>nibbleBits], hexDigits[c&nibbleMask])
	}
}

// appendJSONString appends s as a JSON string. It escapes quotes, backslashes and control
// characters, replaces invalid UTF-8 with U+FFFD and escapes U+2028 and U+2029, like
// encoding/json without HTML escaping. Text is copied 8 bytes per step while it is checked.
func appendJSONString(buf []byte, s string) []byte {
	buf = append(buf, '"')

	for len(s) >= swarWidth {
		buf = slices.Grow(buf, len(s)+maxJSONEscape)

		word := binary.LittleEndian.Uint64(unsafe.Slice(unsafe.StringData(s), swarWidth))
		binary.LittleEndian.PutUint64(buf[len(buf):len(buf)+swarWidth], word)

		special := specialJSONBytes(word)
		if special == 0 {
			buf, s = buf[:len(buf)+swarWidth], s[swarWidth:]
			continue
		}

		plain := bits.TrailingZeros64(special) / swarWidth
		buf, s = appendJSONChar(buf[:len(buf)+plain], s[plain:])
	}

	for len(s) > 0 {
		buf, s = appendJSONChar(buf, s)
	}

	return append(buf, '"')
}

// maxJSONEscape is the length of the longest escape.
const maxJSONEscape = len(`\u2028`)

// appendJSONChar appends the first character of s and returns the rest of it.
func appendJSONChar(buf []byte, s string) (out []byte, rest string) {
	c := s[0]

	if c < utf8.RuneSelf {
		if c >= firstPrintable && c != '"' && c != '\\' {
			return append(buf, c), s[1:]
		}

		return appendEscapedASCII(buf, c), s[1:]
	}

	r, size := utf8.DecodeRuneInString(s)

	switch {
	case r == utf8.RuneError && size == 1:
		buf = append(buf, `\ufffd`...)
	case r == '\u2028' || r == '\u2029':
		buf = append(buf, '\\', 'u', '2', '0', '2', hexDigits[r&nibbleMask])
	default:
		buf = append(buf, s[:size]...)
	}

	return buf, s[size:]
}

// ---- sarif ----

// sarifFormat is a SARIF 2.1.0 log for code scanning. Fixed issues are left out, and columns are
// UTF-16 code units as SARIF requires. The rules that reported come after the results, in the
// order of their first one, which gives a rule its index: only the writer knows it, so results
// leave room for it.
func sarifFormat(r *report) format {
	index := make([]int, rules.RuleIDLimit()+1) // of each slot, counted from 1; 0 has not reported
	ids := make([]uint16, 0, typicalReportedRules)

	return format{
		separated: true,
		open: func(buf []byte) []byte {
			return append(appendSARIFOpening(buf, r.base), `"columnKind":"utf16CodeUnits","results":[`...)
		},
		issues: func(src *sourceFiles) issueAppender {
			results := sarifResults{cols: utf16Columns{sources: src}, paths: relPaths{base: r.base}}

			return func(c *chunk, issue *rules.Issue) {
				if !issue.WasFixed() {
					results.appendResult(c, issue)
				}
			}
		},
		complete: func(c *chunk) {
			for _, ref := range c.ruleRefs {
				if index[ref.slot] == 0 {
					ids = append(ids, ref.slot)
					index[ref.slot] = len(ids)
				}

				strconv.AppendInt(c.buf[ref.end-ruleIndexWidth:ref.end-ruleIndexWidth], int64(index[ref.slot]-1), 10)
			}
		},
		close: func(buf []byte) []byte {
			buf = append(buf, "\n],"...)
			buf = appendSARIFDriver(buf)
			buf = appendSARIFRules(buf, ids)

			return append(appendSARIFInvocation(append(buf, "]}},"...), r.unchecked), "}]}\n"...)
		},
	}
}

// ruleIndexWidth is the room a SARIF result leaves for its rule's index. JSON allows the spaces
// that stay when the index is shorter.
const ruleIndexWidth = 3

// ruleRef is where in a chunk the index of a rule goes.
type ruleRef struct {
	end  int
	slot uint16
}

func appendSARIFRules(buf []byte, ids []uint16) []byte {
	for i, id := range ids {
		if i > 0 {
			buf = append(buf, ',')
		}

		rule := ruleOut(id)

		buf = append(buf, `{"id":`...)
		buf = append(buf, rule.jsonName...)
		buf = append(buf, `,"helpUri":`...)
		buf = append(buf, rule.jsonDocs...)
		buf = append(buf, `,"properties":{"serenityId":`...)
		buf = strconv.AppendUint(buf, uint64(id), 10)
		buf = append(buf, `}}`...)
	}

	return buf
}

// sarifResults writes SARIF results. It keeps the artifact location of the last path and a
// message buffer between issues, as consecutive issues mostly share a file.
type sarifResults struct {
	cols   utf16Columns
	paths  relPaths
	uri    []byte
	uriFor string
	msg    []byte
}

func (s *sarifResults) appendResult(c *chunk, issue *rules.Issue) {
	if issue.Path != s.uriFor || s.uri == nil {
		s.uriFor = issue.Path
		s.uri = appendSARIFArtifact(s.uri[:0], s.paths.of(issue.Path), issue.Path)
	}

	slot := min(int(issue.ID), rules.RuleIDLimit()) // the last one is for ids that no rule has
	start, end := issueSpan(issue)

	buf := append(c.buf, ",\n"+`{"ruleId":`...)
	buf = append(buf, ruleOut(uint16(slot)).jsonName...)
	buf = append(buf, `,"ruleIndex":`...)
	buf = append(buf, "   "[:ruleIndexWidth]...)
	c.ruleRefs = append(c.ruleRefs, ruleRef{end: len(buf), slot: uint16(slot)})
	buf = append(buf, `,"level":"`...)
	buf = append(buf, sarifLevel(issue.Severity)...)

	s.msg = rules.AppendMessage(s.msg[:0], issue)
	buf = append(buf, `","message":{"text":`...)
	buf = appendJSONString(buf, unsafe.String(unsafe.SliceData(s.msg), len(s.msg)))
	buf = append(buf, `},"locations":[{"physicalLocation":{"artifactLocation":`...)
	buf = append(buf, s.uri...)
	buf = append(buf, `,"region":{"startLine":`...)
	buf = strconv.AppendUint(buf, uint64(issue.Line), 10)
	buf = append(buf, `,"startColumn":`...)
	buf = strconv.AppendInt(buf, int64(s.cols.convert(issue.Path, int(issue.Line), start)), 10)

	if end > 0 {
		buf = append(buf, `,"endColumn":`...)
		buf = strconv.AppendInt(buf, int64(s.cols.convert(issue.Path, int(issue.Line), end)), 10)
	}

	buf = append(buf, `}}}]`...)
	if edits := s.cols.sources.fixEdits(issue); len(edits) > 0 {
		buf = s.appendFix(buf, edits)
	}
	buf = append(buf, `,"properties":{"fix":"`...)
	buf = append(buf, fixState(issue)...)

	c.buf = append(buf, `"}}`...)
}

// writeSARIFError writes a SARIF log with no results whose invocation reports err.
func writeSARIFError(w io.Writer, err error, base string) error {
	buf := make([]byte, 0, sarifErrorDocumentSize)
	buf = appendSARIFOpening(buf, base)
	buf = appendSARIFDriver(buf)
	buf = append(appendSARIFInvocation(append(buf, `]}},"results":[],`...), err), "}]}\n"...)

	if _, err := w.Write(buf); err != nil {
		return exception.InternalError("could not write the error document: %w", err)
	}

	return nil
}

// appendSARIFInvocation says whether the run went well, and what went wrong when it did not.
func appendSARIFInvocation(buf []byte, err error) []byte {
	if err == nil {
		return append(buf, `"invocations":[{"executionSuccessful":true}]`...)
	}

	buf = append(buf, `"invocations":[{"executionSuccessful":false,`...)
	buf = append(buf, `"toolExecutionNotifications":[{"level":"error","message":{"text":`...)
	buf = appendJSONString(buf, exception.Message(err))
	buf = append(buf, `},"properties":{"kind":`...)
	buf = appendJSONString(buf, exception.Kind(err))

	if hint := exception.Hint(err); hint != "" {
		buf = append(buf, `,"hint":`...)
		buf = appendJSONString(buf, hint)
	}

	return append(buf, "}}]}]"...)
}

// appendSARIFOpening opens the log and its run.
func appendSARIFOpening(buf []byte, base string) []byte {
	buf = append(buf, `{"$schema":"`+sarifSchemaURI+`","version":"2.1.0","runs":[{`...)

	if base != "" {
		buf = append(buf, `"originalUriBaseIds":{"%SRCROOT%":{"uri":`...)
		buf = appendJSONString(buf, fileURI(base, true))
		buf = append(buf, `}},`...)
	}

	return buf
}

// appendSARIFDriver describes Serenity and opens its rules array.
func appendSARIFDriver(buf []byte) []byte {
	buf = append(buf, `"tool":{"driver":{"name":"serenity","version":`...)
	buf = appendJSONString(buf, version.Version)
	buf = append(buf, `,"informationUri":`...)
	buf = appendJSONString(buf, version.DocsURL)

	return append(buf, `,"rules":[`...)
}

// appendSARIFArtifact appends the artifactLocation for rel, the path relative to the base
// (or absolute when outside it); path is the original path.
func appendSARIFArtifact(buf []byte, rel, path string) []byte {
	if filepath.IsAbs(filepath.FromSlash(rel)) {
		buf = append(buf, `{"uri":`...)
		buf = appendJSONString(buf, fileURI(path, false))

		return append(buf, '}')
	}

	buf = append(buf, `{"uri":`...)
	buf = appendJSONString(buf, (&url.URL{Path: rel}).String()) // ./a:b.go, as a is not a scheme

	return append(buf, `,"uriBaseId":"%SRCROOT%"}`...)
}

func fileURI(path string, dir bool) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}

	if dir && !strings.HasSuffix(p, "/") {
		p += "/"
	}

	return (&url.URL{Scheme: "file", Path: p}).String()
}

func sarifLevel(s rules.Severity) string {
	switch s {
	case rules.SeverityError:
		return "error"
	case rules.SeverityInfo:
		return "note"
	default:
		return "warning"
	}
}

// utf16Columns converts 1-based byte columns to 1-based UTF-16 columns. Issues arrive
// sorted, so it remembers whether the last line was ASCII, where both columns match.
type utf16Columns struct {
	sources *sourceFiles
	place   place  // of the last issue
	text    string // its line
	ascii   bool   // or the line cannot be read
}

func (c *utf16Columns) convert(path string, line, col int) int {
	if col <= 1 {
		return col
	}

	if at := c.sources.place(path, line); at != c.place {
		c.place = at
		c.text, _ = cutLine(c.sources.from(path, line))
		c.ascii = isASCII(c.text)
	}

	if c.ascii {
		return col
	}

	prefix := c.text
	if col-1 < len(prefix) {
		prefix = prefix[:col-1]
	}

	units := 0
	for _, r := range prefix {
		units += utf16.RuneLen(r)
	}

	// Columns past the end of the line (max-line-length's end) keep their distance from it.
	if extra := col - 1 - len(prefix); extra > 0 {
		units += extra
	}

	return units + 1
}

func isASCII(s string) bool {
	i := 0
	for ; i+swarWidth <= len(s); i += swarWidth {
		if *(*uint64)(unsafe.Pointer(unsafe.StringData(s[i:])))&swarHi != 0 {
			return false
		}
	}

	for ; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}

	return true
}
