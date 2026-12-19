package check

import (
	"io"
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

// sink buffers a format's bytes and hands them to the destination in large writes. Writers
// append straight into buf, so there is one copy from the formatter to the kernel.
type sink struct {
	w   io.Writer
	buf []byte
	err error
}

const (
	sinkSize      = 256 * 1024
	sinkHighWater = sinkSize - 8*1024
)

func newSink(w io.Writer) *sink {
	return &sink{w: w, buf: make([]byte, 0, sinkSize)}
}

// spill writes the buffer out once it nears capacity. Call it between records.
func (s *sink) spill() {
	if len(s.buf) >= sinkHighWater {
		s.flush()
	}
}

func (s *sink) flush() {
	if s.err == nil && len(s.buf) > 0 {
		_, s.err = s.w.Write(s.buf)
	}

	s.buf = s.buf[:0]
}

func (s *sink) close() error {
	s.flush()
	return s.err
}

// ---- concise ----

// writeConcise prints one `path:line:col: severity rule: message` line per unfixed issue.
func writeConcise(w io.Writer, r *report) error {
	out := newSink(w)
	paths := relPaths{base: r.cwd}

	for i := range r.issues {
		issue := &r.issues[i]
		if issue.WasFixed() {
			continue
		}

		start, _ := issueSpan(issue)
		buf := out.buf

		buf = append(buf, paths.of(issue.Path)...)
		buf = append(buf, ':')
		buf = strconv.AppendUint(buf, uint64(issue.Line), 10)
		buf = append(buf, ':')
		buf = strconv.AppendInt(buf, int64(start), 10)
		buf = append(buf, ": "...)
		buf = append(buf, issue.Severity.Name()...)
		buf = append(buf, ' ')
		buf = append(buf, ruleOut(issue.ID).name...)
		buf = append(buf, ": "...)
		from := len(buf)
		buf = rules.AppendMessage(buf, issue)
		flattenLineBreaks(buf[from:])

		switch {
		case issue.RequiresUnsafeFix():
			buf = append(buf, " [unsafe fix]"...)
		case issue.IsFixable():
			buf = append(buf, " [fixable]"...)
		}

		out.buf = append(buf, '\n')
		out.spill()
	}

	return out.close()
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

// writeGitHub prints a GitHub Actions workflow command per unfixed issue, which GitHub
// shows as an annotation on the changed file.
func writeGitHub(w io.Writer, r *report) error {
	out := newSink(w)
	paths := relPaths{base: r.base}
	var msg []byte

	for i := range r.issues {
		issue := &r.issues[i]
		if issue.WasFixed() {
			continue
		}

		start, end := issueSpan(issue)
		buf := out.buf

		buf = append(buf, "::"...)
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

		out.buf = append(buf, '\n')
		out.spill()
	}

	return out.close()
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

// writeJSON writes one document: a summary and every diagnostic, one per line, sorted.
func writeJSON(w io.Writer, r *report) error {
	out := newSink(w)
	buf := out.buf

	buf = append(buf, `{"version":`...)
	buf = strconv.AppendInt(buf, jsonSchemaVersion, 10)
	buf = append(buf, `,"serenity":`...)
	buf = appendJSONString(buf, version.Version)
	buf = append(buf, `,"summary":{"total":`...)
	buf = strconv.AppendInt(buf, int64(r.total()), 10)
	buf = appendJSONIntField(buf, "errors", r.errors)
	buf = appendJSONIntField(buf, "warnings", r.warnings)
	buf = appendJSONIntField(buf, "infos", r.infos)
	buf = appendJSONIntField(buf, "fixable", r.fixables)
	buf = appendJSONIntField(buf, "unsafeFixable", r.unsafeFixables)
	buf = appendJSONIntField(buf, "fixed", r.fixed)
	buf = append(buf, `,"failOn":`...)
	buf = appendJSONString(buf, r.failOn.String())
	buf = append(buf, `,"failed":`...)
	buf = strconv.AppendBool(buf, r.failed())
	buf = append(buf, `,"limitReached":`...)
	buf = strconv.AppendBool(buf, r.limitReached)
	out.buf = append(buf, `},"diagnostics":[`...)

	paths := relPaths{base: r.cwd}
	var msg []byte

	for i := range r.issues {
		if i > 0 {
			out.buf = append(out.buf, ',')
		}

		out.buf = append(out.buf, '\n')
		out.buf, msg = r.appendJSONDiagnostic(out.buf, msg, &r.issues[i], &paths)
		out.spill()
	}

	if len(r.issues) > 0 {
		out.buf = append(out.buf, '\n')
	}

	out.buf = append(out.buf, "]}\n"...)

	return out.close()
}

// appendJSONDiagnostic appends one diagnostic. msg is scratch space for the message, returned
// so the caller can reuse it.
func (r *report) appendJSONDiagnostic(buf, msg []byte, issue *rules.Issue, paths *relPaths) (out, scratch []byte) {
	rule := ruleOut(issue.ID)
	start, end := issueSpan(issue)

	buf = append(buf, `{"rule":`...)
	buf = append(buf, rule.jsonName...)
	buf = append(buf, `,"id":`...)
	buf = strconv.AppendUint(buf, uint64(issue.ID), 10)
	buf = append(buf, `,"severity":"`...)
	buf = append(buf, issue.Severity.Name()...)
	buf = append(buf, `","path":`...)
	buf = appendJSONString(buf, paths.of(issue.Path))
	buf = append(buf, `,"line":`...)
	buf = strconv.AppendUint(buf, uint64(issue.Line), 10)
	buf = append(buf, `,"column":`...)
	buf = strconv.AppendInt(buf, int64(start), 10)

	if end > 0 {
		buf = append(buf, `,"endColumn":`...)
		buf = strconv.AppendInt(buf, int64(end), 10)
	}

	msg = rules.AppendMessage(msg[:0], issue)
	buf = append(buf, `,"message":`...)
	buf = appendJSONString(buf, unsafe.String(unsafe.SliceData(msg), len(msg)))
	buf = append(buf, `,"fix":"`...)
	buf = append(buf, fixState(issue)...)
	buf = append(buf, `","docs":`...)
	buf = append(buf, rule.jsonDocs...)

	// A fixed issue describes code that is gone, so it has no source line.
	if !issue.WasFixed() {
		if line, ok := r.sources.line(issue.Path, int(issue.Line)); ok && len(line) <= maxSourceBytes {
			buf = append(buf, `,"source":`...)
			buf = appendJSONString(buf, line)
		}
	}

	return append(buf, '}'), msg
}

// writeJSONError writes the document a failed run leaves on stdout, so a reader that
// expects JSON always gets JSON.
func writeJSONError(w io.Writer, err error) error {
	buf := make([]byte, 0, jsonErrorDocumentSize)

	buf = append(buf, `{"version":`...)
	buf = strconv.AppendInt(buf, jsonSchemaVersion, 10)
	buf = append(buf, `,"serenity":`...)
	buf = appendJSONString(buf, version.Version)
	buf = append(buf, `,"error":{"kind":`...)
	buf = appendJSONString(buf, exception.Kind(err))
	buf = append(buf, `,"message":`...)
	buf = appendJSONString(buf, exception.Message(err))

	if hint := exception.Hint(err); hint != "" {
		buf = append(buf, `,"hint":`...)
		buf = appendJSONString(buf, hint)
	}

	buf = append(buf, "}}\n"...)
	if _, err := w.Write(buf); err != nil {
		return exception.InternalError("could not write the error document: %w", err)
	}

	return nil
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

// plainJSONWord reports whether 8 bytes need no JSON escaping and are all ASCII: no control
// character, quote or backslash. It tests the 8 bytes at once (SWAR).
func plainJSONWord(x uint64) bool {
	ctrl := (x - swarLo*firstPrintable) & ^x & swarHi
	q := x ^ (swarLo * '"')
	quote := (q - swarLo) & ^q & swarHi
	b := x ^ (swarLo * '\\')
	backslash := (b - swarLo) & ^b & swarHi

	return (ctrl | quote | backslash | x&swarHi) == 0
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
// encoding/json without HTML escaping. Plain ASCII is copied 8 bytes per step.
func appendJSONString(buf []byte, s string) []byte {
	buf = append(buf, '"')
	start := 0
	i := 0

	for i < len(s) {
		for i+swarWidth <= len(s) && plainJSONWord(*(*uint64)(unsafe.Pointer(unsafe.StringData(s[i:])))) {
			i += swarWidth
		}

		if i >= len(s) {
			break
		}

		c := s[i]

		if c < utf8.RuneSelf {
			if c >= firstPrintable && c != '"' && c != '\\' {
				i++
				continue
			}

			buf = appendEscapedASCII(append(buf, s[start:i]...), c)
			i++
			start = i

			continue
		}

		r, size := utf8.DecodeRuneInString(s[i:])

		switch {
		case r == utf8.RuneError && size == 1:
			buf = append(buf, s[start:i]...)
			buf = append(buf, `\ufffd`...)
			start = i + size
		case r == '\u2028' || r == '\u2029':
			buf = append(buf, s[start:i]...)
			buf = append(buf, '\\', 'u', '2', '0', '2', hexDigits[r&nibbleMask])
			start = i + size
		}

		i += size
	}

	buf = append(buf, s[start:]...)

	return append(buf, '"')
}

// ---- sarif ----

// writeSARIF writes a SARIF 2.1.0 log for code scanning. Fixed issues are left out, rules
// list only the rules that reported, and columns are UTF-16 code units as SARIF requires.
func writeSARIF(w io.Writer, r *report) error {
	index, ids := sarifRuleIndex(r.issues)

	out := newSink(w)
	out.buf = appendSARIFHeader(out.buf, r.base)
	out.buf = appendSARIFRules(out.buf, ids)
	out.buf = append(out.buf, `]}},"columnKind":"utf16CodeUnits","results":[`...)

	results := sarifResults{
		index: index,
		cols:  utf16Columns{sources: r.sources},
		paths: relPaths{base: r.base},
	}
	first := true

	for i := range r.issues {
		issue := &r.issues[i]
		if issue.WasFixed() {
			continue
		}

		if !first {
			out.buf = append(out.buf, ',')
		}

		first = false
		out.buf = results.appendResult(out.buf, issue)
		out.spill()
	}

	out.buf = append(out.buf, "\n],\"invocations\":[{\"executionSuccessful\":true}]}]}\n"...)

	return out.close()
}

// sarifRuleIndex lists the rules that reported, by name, and maps each rule id (the slot
// past the table: unknown ids) to its place in that list.
func sarifRuleIndex(issues []rules.Issue) ([]int32, []uint16) {
	index := make([]int32, len(ruleOutputs)+1)
	ids := make([]uint16, 0, typicalReportedRules)

	for i := range issues {
		issue := &issues[i]
		if issue.WasFixed() {
			continue
		}

		slot := min(int(issue.ID), len(ruleOutputs))
		if index[slot] == 0 {
			index[slot] = -1
			ids = append(ids, uint16(slot))
		}
	}

	slices.SortFunc(ids, func(a, b uint16) int {
		return strings.Compare(sarifRule(a).name, sarifRule(b).name)
	})

	for i, id := range ids {
		index[id] = int32(i)
	}

	return index, ids
}

func appendSARIFRules(buf []byte, ids []uint16) []byte {
	for i, id := range ids {
		if i > 0 {
			buf = append(buf, ',')
		}

		rule := sarifRule(id)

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
	index  []int32
	cols   utf16Columns
	paths  relPaths
	uri    []byte
	uriFor string
	msg    []byte
}

func (s *sarifResults) appendResult(buf []byte, issue *rules.Issue) []byte {
	if issue.Path != s.uriFor || s.uri == nil {
		s.uriFor = issue.Path
		s.uri = appendSARIFArtifact(s.uri[:0], s.paths.of(issue.Path), issue.Path)
	}

	slot := min(int(issue.ID), len(ruleOutputs))
	start, end := issueSpan(issue)

	buf = append(buf, "\n"+`{"ruleId":`...)
	buf = append(buf, sarifRule(uint16(slot)).jsonName...)
	buf = append(buf, `,"ruleIndex":`...)
	buf = strconv.AppendInt(buf, int64(s.index[slot]), 10)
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

	buf = append(buf, `}}}],"properties":{"fix":"`...)
	buf = append(buf, fixState(issue)...)

	return append(buf, `"}}`...)
}

// sarifRule returns the rule for a SARIF slot; the slot past the table holds unknown ids.
func sarifRule(slot uint16) *ruleOutput {
	if int(slot) >= len(ruleOutputs) {
		return &unknownRule
	}

	return &ruleOutputs[slot]
}

// writeSARIFError writes a SARIF log with no results whose invocation reports err.
func writeSARIFError(w io.Writer, err error, base string) error {
	buf := make([]byte, 0, sarifErrorDocumentSize)
	buf = appendSARIFHeader(buf, base)
	buf = append(buf, `]}},"results":[],"invocations":[{"executionSuccessful":false,`...)
	buf = append(buf, `"toolExecutionNotifications":[{"level":"error","message":{"text":`...)
	buf = appendJSONString(buf, exception.Message(err))
	buf = append(buf, `},"properties":{"kind":`...)
	buf = appendJSONString(buf, exception.Kind(err))

	if hint := exception.Hint(err); hint != "" {
		buf = append(buf, `,"hint":`...)
		buf = appendJSONString(buf, hint)
	}

	buf = append(buf, "}}]}]}]}\n"...)
	if _, err := w.Write(buf); err != nil {
		return exception.InternalError("could not write the error document: %w", err)
	}

	return nil
}

// appendSARIFHeader opens the log, the run and the driver's rules array.
func appendSARIFHeader(buf []byte, base string) []byte {
	buf = append(buf, `{"$schema":"`+sarifSchemaURI+`","version":"2.1.0","runs":[{`...)

	if base != "" {
		buf = append(buf, `"originalUriBaseIds":{"%SRCROOT%":{"uri":`...)
		buf = appendJSONString(buf, fileURI(base, true))
		buf = append(buf, `}},`...)
	}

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
	buf = appendJSONString(buf, (&url.URL{Path: rel}).EscapedPath())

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
	sources   *sourceFiles
	path      string
	line      int
	text      string
	ascii     bool
	available bool
}

func (c *utf16Columns) convert(path string, line, col int) int {
	if col <= 1 {
		return col
	}

	if path != c.path || line != c.line {
		c.path, c.line = path, line
		c.text, c.available = c.sources.line(path, line)
		c.ascii = c.available && isASCII(c.text)
	}

	if !c.available || c.ascii {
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
