package check

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"github.com/serenitysz/serenity/internal/changes"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

// report is the result of one check run, shared by every output format.
type report struct {
	cwd string
	// base is the directory github and sarif paths are relative to: the GitHub Actions
	// workspace when the working directory is inside it, otherwise cwd.
	base string
	// blob is the start of the URL of a file under base on GitHub, or "" when it is not there.
	blob         string
	failOn       rules.FailOn
	writeMode    bool
	limitReached bool
	suppressed   int // see suppressedTotal
	fixPasses    int // how many times it fixed the package that took the most
	// changes are those that the run is about, nil when it is about all the code, and changedFiles is how
	// many files it linted because of them.
	changes      *changes.Set
	changedFiles int
	counts
}

// suppressedTotal returns how many issues comments suppress. ok is false in a run that did not look
// at every file: one that reached its limit, or that is about changes.
func (r *report) suppressedTotal() (n int, ok bool) {
	return r.suppressed, !r.limitReached && r.changes == nil
}

// counts sums up issues.
type counts struct {
	total          int
	errors         int
	warnings       int
	infos          int
	fixed          int
	fixables       int
	unsafeFixables int
	failing        int
}

func newReport(failOn rules.FailOn) *report {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}

	r := &report{cwd: cwd, failOn: failOn}

	base, isRepository := ciBase(cwd)
	r.base = base

	if sha := os.Getenv("GITHUB_SHA"); isRepository && sha != "" {
		r.blob = os.Getenv("GITHUB_SERVER_URL") + "/" + os.Getenv("GITHUB_REPOSITORY") + "/blob/" + sha + "/"
	}

	return r
}

// count sums up issues, which it does not keep.
func count(issues []rules.Issue, failOn rules.FailOn) counts {
	c := counts{total: len(issues)}

	for i := range issues {
		issue := &issues[i]

		switch issue.Severity {
		case rules.SeverityError:
			c.errors++
		case rules.SeverityInfo:
			c.infos++
		default:
			c.warnings++
		}

		switch {
		case issue.WasFixed():
			c.fixed++
			continue
		case issue.RequiresUnsafeFix():
			c.unsafeFixables++
		case issue.IsFixable():
			c.fixables++
		}

		if failOn.Fails(issue.Severity) {
			c.failing++
		}
	}

	return c
}

func (c *counts) add(more counts) {
	c.total += more.total
	c.errors += more.errors
	c.warnings += more.warnings
	c.infos += more.infos
	c.fixed += more.fixed
	c.fixables += more.fixables
	c.unsafeFixables += more.unsafeFixables
	c.failing += more.failing
}

func (r *report) failed() bool {
	return r.failing > 0
}

// ciBase returns GITHUB_WORKSPACE when cwd lies inside it, otherwise cwd. GitHub resolves
// annotation files and SARIF URIs from the repository root, which differs from cwd when a
// job runs in a subdirectory.
func ciBase(cwd string) (base string, isWorkspace bool) {
	ws := os.Getenv("GITHUB_WORKSPACE")
	if ws == "" || cwd == "" {
		return cwd, false
	}

	ws = filepath.Clean(ws)
	if within(cwd, ws) {
		return ws, true
	}

	// os.Getwd may resolve symlinks that GITHUB_WORKSPACE keeps: on macOS, /var is a link
	// to /private/var. Compare with the resolved workspace, whose form cwd then shares.
	if real, err := filepath.EvalSymlinks(ws); err == nil && real != ws && within(cwd, real) {
		return real, true
	}

	return cwd, false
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
	// jsonStart is how a JSON diagnostic of the rule starts, up to its id.
	jsonStart []byte
}

func newRuleOutput(name string) ruleOutput {
	docs := version.RuleDocsURL(name)
	jsonName := appendJSONString(nil, name)

	return ruleOutput{
		name:      name,
		docs:      docs,
		jsonName:  jsonName,
		jsonDocs:  appendJSONString(nil, docs),
		jsonStart: slices.Concat([]byte(`{"rule":`), jsonName, []byte(`,"id":`)),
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
// not know where the problem ends. A //line directive can leave the column unknown.
func issueSpan(issue *rules.Issue) (start, end int) {
	if issue.Column < 1 {
		return 1, 0
	}

	return int(issue.Column), int(issue.EndColumn)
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

// sourceFiles serves lines of the file being written. The linter hands over the files it
// parsed, with their lines already found. Others, such as those of a package the cache had, are
// read again: issues come sorted by path, so it keeps one of them at a time in a buffer it
// reuses, and memory stays at the largest file.
//
// Lines it returns are valid until the next call with another path, or another linted.
type sourceFiles struct {
	linted linter.Sources
	path   string
	data   []byte
	starts []int // byte offset of each line start
	ok     bool

	// buf and index are the memory of data and starts for a file it reads.
	buf   []byte
	index []int
}

// use sets the files the linter parsed for the next issues.
func (s *sourceFiles) use(linted linter.Sources) {
	*s = sourceFiles{linted: linted, buf: s.buf, index: s.index}
}

func (s *sourceFiles) load(path string) bool {
	if path == s.path {
		return s.ok
	}

	s.path, s.ok = path, false

	src := s.linted.Find(path)
	if src != nil && src.Lines != nil {
		s.data, s.starts, s.ok = src.Data, src.Lines, true
		return true
	}

	s.data, s.starts = nil, nil

	switch {
	case path == "":
		return false
	case src != nil:
		s.data = src.Data
	default:
		data, err := readfile.Into(s.buf, path)
		if err != nil {
			return false
		}

		s.buf, s.data = data, data
	}

	s.starts = s.index[:0]

	if len(s.data) > 0 {
		s.starts = append(s.starts, 0)

		for off := 0; ; {
			i := bytes.IndexByte(s.data[off:], '\n')
			if i < 0 {
				break
			}

			off += i + 1
			if off < len(s.data) {
				s.starts = append(s.starts, off)
			}
		}
	}

	s.index, s.ok = s.starts, true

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
	start := s.starts[n-1]
	end := len(s.data)

	if n < len(s.starts) {
		end = s.starts[n] - 1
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
