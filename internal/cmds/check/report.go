package check

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"github.com/serenitysz/serenity/internal/parallel"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

// report is the result of one check run, shared by every output format.
type report struct {
	cwd string
	// base is the directory github and sarif paths are relative to: the GitHub Actions
	// workspace when the working directory is inside it, otherwise cwd.
	base           string
	workers        int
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

func newReport(issues []rules.Issue, failOn rules.FailOn, maxIssues, workers int) *report {
	issues = sortIssues(issues, workers)

	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}

	r := &report{
		cwd:          cwd,
		base:         ciBase(cwd),
		workers:      workers,
		issues:       issues,
		failOn:       failOn,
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

// fileRun is a stretch of issues that share a path.
type fileRun struct {
	path       string
	start, end int
}

// fileRuns splits issues where the path changes.
func fileRuns(issues []rules.Issue) []fileRun {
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

	return runs
}

// sortIssues orders issues by path, then by rules.ComparePosition, and returns the sorted slice.
//
// The linter already emits each file's issues together, mostly in source order, so it sorts
// whole runs of one file by path and each run by position, instead of comparing paths
// O(n log n) times. Already-ordered input costs one pass and no allocation.
func sortIssues(issues []rules.Issue, workers int) []rules.Issue {
	if len(issues) <= 1 {
		return issues
	}

	runs := fileRuns(issues)
	byPath := func(a, b fileRun) int { return strings.Compare(a.path, b.path) }

	if slices.IsSortedFunc(runs, byPath) {
		for _, run := range runs {
			rules.SortByPosition(issues[run.start:run.end])
		}

		return issues
	}

	slices.SortStableFunc(runs, byPath)

	// Runs of one path become one group: groups[i] is its first run, starts[i] its place in out.
	groups := make([]int, 0, len(runs)+1)
	starts := make([]int, 0, len(runs)+1)
	total := 0

	for i, run := range runs {
		if i == 0 || runs[i-1].path != run.path {
			groups = append(groups, i)
			starts = append(starts, total)
		}

		total += run.end - run.start
	}

	groups = append(groups, len(runs))
	starts = append(starts, total)
	out := make([]rules.Issue, total)

	parallel.For(workers, len(groups)-1, func(g int) {
		dst := out[starts[g]:starts[g]:starts[g+1]]
		for _, run := range runs[groups[g]:groups[g+1]] {
			dst = append(dst, issues[run.start:run.end]...)
		}

		rules.SortByPosition(dst)
	})

	return out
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

	data, err := readfile.Into(s.data, path)
	if err != nil {
		return false
	}

	s.data = data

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
