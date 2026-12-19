package check

import (
	"bytes"
	"cmp"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

// report is the result of one check run, shared by every output format.
type report struct {
	cwd string
	// base is the directory github and sarif paths are relative to: the GitHub Actions
	// workspace when the working directory is inside it, otherwise cwd.
	base           string
	sources        *sourceFiles
	issues         []rules.Issue
	errors         int
	warnings       int
	infos          int
	fixed          int
	fixables       int
	unsafeFixables int
	failing        int
	failOn         rules.FailOn
	writeMode      bool
	limitReached   bool
}

func newReport(issues []rules.Issue, failOn rules.FailOn, maxIssues int, writeMode bool) *report {
	issues = sortIssues(issues)

	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}

	r := &report{
		cwd:          cwd,
		base:         ciBase(cwd),
		sources:      newSourceFiles(),
		issues:       issues,
		failOn:       failOn,
		writeMode:    writeMode,
		limitReached: maxIssues > 0 && len(issues) >= maxIssues,
	}

	for i := range issues {
		issue := &issues[i]

		switch issue.Severity {
		case rules.SeverityError:
			r.errors++
		case rules.SeverityInfo:
			r.infos++
		default:
			r.warnings++
		}

		switch {
		case issue.WasFixed():
			r.fixed++
			continue
		case issue.RequiresUnsafeFix():
			r.unsafeFixables++
		case issue.IsFixable():
			r.fixables++
		}

		if failOn.Fails(issue.Severity) {
			r.failing++
		}
	}

	return r
}

// comparePosition orders issues of one file: line, column, rule id, then every other field
// so the order is total and never depends on worker timing.
func comparePosition(a, b *rules.Issue) int {
	if c := cmp.Compare(a.Line, b.Line); c != 0 {
		return c
	}

	if c := cmp.Compare(a.Column, b.Column); c != 0 {
		return c
	}

	if c := cmp.Compare(a.ID, b.ID); c != 0 {
		return c
	}

	if c := cmp.Compare(a.Severity, b.Severity); c != 0 {
		return c
	}

	if c := strings.Compare(a.ArgStr1, b.ArgStr1); c != 0 {
		return c
	}

	if c := cmp.Compare(a.ArgInt1, b.ArgInt1); c != 0 {
		return c
	}

	if c := cmp.Compare(a.ArgInt2, b.ArgInt2); c != 0 {
		return c
	}

	return cmp.Compare(a.Flags, b.Flags)
}

// fileRun is a stretch of issues that share a path.
type fileRun struct {
	path       string
	start, end int
}

// sortIssues orders issues by path, then by comparePosition, and returns the sorted slice.
//
// The linter already emits each file's issues together, mostly in source order, so it sorts
// whole runs of one file by path and each run by position, instead of comparing paths
// O(n log n) times. Already-ordered input costs one pass and no allocation.
func sortIssues(issues []rules.Issue) []rules.Issue {
	if len(issues) <= 1 {
		return issues
	}

	// Most runs report on few files; append grows the list for the others.
	const typicalFiles = 64

	runs := make([]fileRun, 0, typicalFiles)
	start := 0

	for i := 1; i <= len(issues); i++ {
		if i < len(issues) && issues[i].Path == issues[start].Path {
			continue
		}

		runs = append(runs, fileRun{path: issues[start].Path, start: start, end: i})
		start = i
	}

	inOrder := true
	for i := 1; i < len(runs); i++ {
		if runs[i-1].path >= runs[i].path {
			inOrder = false
			break
		}
	}

	if inOrder {
		for _, run := range runs {
			sortRun(issues[run.start:run.end])
		}

		return issues
	}

	slices.SortStableFunc(runs, func(a, b fileRun) int {
		return strings.Compare(a.path, b.path)
	})

	out := make([]rules.Issue, 0, len(issues))

	for i := 0; i < len(runs); {
		j := i + 1
		for j < len(runs) && runs[j].path == runs[i].path {
			j++
		}

		from := len(out)
		for _, run := range runs[i:j] {
			out = append(out, issues[run.start:run.end]...)
		}

		sortRun(out[from:])
		i = j
	}

	return out
}

func sortRun(run []rules.Issue) {
	for i := 1; i < len(run); i++ {
		if comparePosition(&run[i-1], &run[i]) > 0 {
			slices.SortFunc(run, func(a, b rules.Issue) int { return comparePosition(&a, &b) })
			return
		}
	}
}

func (r *report) total() int {
	return len(r.issues)
}

func (r *report) failed() bool {
	return r.failing > 0
}

// ciBase returns GITHUB_WORKSPACE when cwd lies inside it, otherwise cwd. GitHub resolves
// annotation files and SARIF URIs from the repository root, which differs from cwd when a
// job runs in a subdirectory.
func ciBase(cwd string) string {
	ws := os.Getenv("GITHUB_WORKSPACE")
	if ws == "" || cwd == "" {
		return cwd
	}

	ws = filepath.Clean(ws)
	if within(cwd, ws) {
		return ws
	}

	// os.Getwd may resolve symlinks that GITHUB_WORKSPACE keeps: on macOS, /var is a link
	// to /private/var. Compare with the resolved workspace, whose form cwd then shares.
	if real, err := filepath.EvalSymlinks(ws); err == nil && real != ws && within(cwd, real) {
		return real
	}

	return cwd
}

func within(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// relPath returns path relative to the working directory with forward slashes, or the
// cleaned path when it lies outside the working directory.
func relPath(cwd, path string) string {
	if path == "" {
		return path
	}

	if !filepath.IsAbs(path) || cwd == "" {
		return filepath.ToSlash(filepath.Clean(path))
	}

	rel, err := filepath.Rel(cwd, path)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(path)
	}

	return filepath.ToSlash(rel)
}

// relPaths memoizes relPath for the last path: issues come sorted by path, so each file's
// path is computed once instead of once per issue.
type relPaths struct {
	base string
	raw  string
	rel  string
	set  bool
}

func (c *relPaths) of(path string) string {
	if c.set && path == c.raw {
		return c.rel
	}

	c.raw, c.rel, c.set = path, relPath(c.base, path), true

	return c.rel
}

// ruleOutput holds what the outputs print for a rule, built once per process.
type ruleOutput struct {
	name     string
	docs     string
	jsonName []byte // quoted JSON string
	jsonDocs []byte // quoted JSON string
}

func newRuleOutput(name string) ruleOutput {
	docs := version.RuleDocsURL(name)

	return ruleOutput{
		name:     name,
		docs:     docs,
		jsonName: appendJSONString(nil, name),
		jsonDocs: appendJSONString(nil, docs),
	}
}

var unknownRule = newRuleOutput("unknown-rule")

var ruleOutputs = func() []ruleOutput {
	table := make([]ruleOutput, rules.RuleIDLimit())

	for id := range table {
		if meta, ok := rules.GetMetadata(uint16(id)); ok && meta.Name != "" {
			table[id] = newRuleOutput(meta.Name)
		} else {
			table[id] = unknownRule
		}
	}

	return table
}()

func ruleOut(id uint16) *ruleOutput {
	if int(id) < len(ruleOutputs) {
		return &ruleOutputs[id]
	}

	return &unknownRule
}

// issueSpan returns the 1-based byte columns an issue covers. end is 0 when the rule does
// not know where the problem ends. max-line-length points at the first byte over the limit.
func issueSpan(issue *rules.Issue) (start, end int) {
	if issue.ID == rules.MaxLineLengthID {
		start = int(issue.ArgInt1) + 1
		end = int(issue.ArgInt2) + 1

		if end <= start {
			end = start + 1
		}

		return start, end
	}

	start = int(issue.Column)
	if start < 1 {
		start = 1
	}

	return start, 0
}

// fixState names what an automatic fix can do for an issue: safe, unsafe, fixed or none.
func fixState(issue *rules.Issue) string {
	switch {
	case issue.WasFixed():
		return "fixed"
	case issue.RequiresUnsafeFix():
		return "unsafe"
	case issue.IsFixable():
		return "safe"
	default:
		return "none"
	}
}

// sourceFiles serves lines of the file being written. Issues come sorted by path, so it keeps
// one file at a time in a buffer it reuses and indexes line starts once per file: memory stays
// at the largest file and reading a line allocates nothing.
//
// Lines it returns alias that buffer and are valid until the next call with another path.
type sourceFiles struct {
	path   string
	data   []byte
	starts []int32 // byte offset of each line start
	ok     bool
}

func newSourceFiles() *sourceFiles {
	return &sourceFiles{}
}

func (s *sourceFiles) load(path string) bool {
	if path == s.path {
		return s.ok
	}

	s.path, s.ok = path, false
	s.data = s.data[:0]
	s.starts = s.starts[:0]

	if path == "" {
		return false
	}

	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	if info, err := f.Stat(); err == nil && int64(cap(s.data)) < info.Size()+1 {
		s.data = make([]byte, 0, info.Size()+bytes.MinRead)
	}

	buf := bytes.NewBuffer(s.data)
	if _, err := io.Copy(buf, f); err != nil {
		return false
	}

	s.data = buf.Bytes()

	// Offsets are int32; a file over 2 GiB gets no frame or source line.
	if len(s.data) > math.MaxInt32 {
		return false
	}

	if len(s.data) > 0 {
		s.starts = append(s.starts, 0)

		for off := 0; ; {
			i := bytes.IndexByte(s.data[off:], '\n')
			if i < 0 {
				break
			}

			off += i + 1
			if off < len(s.data) {
				s.starts = append(s.starts, int32(off))
			}
		}
	}

	s.ok = true

	return true
}

// lineCount returns the number of lines of path, or 0 when it cannot be read.
func (s *sourceFiles) lineCount(path string) int {
	if !s.load(path) {
		return 0
	}

	return len(s.starts)
}

// line returns a 1-based line without its line ending. The string aliases the file buffer.
func (s *sourceFiles) line(path string, n int) (string, bool) {
	if !s.load(path) || n < 1 || n > len(s.starts) {
		return "", false
	}

	return s.lineAt(n), true
}

// lineAt returns line n of the loaded file; n must be within 1..len(s.starts).
func (s *sourceFiles) lineAt(n int) string {
	start := int(s.starts[n-1])
	end := len(s.data)

	if n < len(s.starts) {
		end = int(s.starts[n]) - 1
	} else if end > start && s.data[end-1] == '\n' {
		end--
	}

	if end > start && s.data[end-1] == '\r' {
		end--
	}

	if end <= start {
		return ""
	}

	return unsafe.String(&s.data[start], end-start)
}
