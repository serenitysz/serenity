package check

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/serenitysz/serenity/internal/changes"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/render"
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
	again        string // see Options.Again
	limitReached bool
	suppressed   int // see suppressedTotal
	fixPasses    int // how many times it fixed the package that took the most
	// changes are those that the run is about, nil when it is about all the code, and changedFiles is how
	// many files it linted because of them.
	changes      *changes.Set
	changedFiles int
	// unchecked says which folders nothing was checked in, and why.
	unchecked error
	counts
}

// suppressedTotal returns how many issues comments suppress. ok is false in a run that did not look
// at every file: one that reached its limit, that is about changes, or that left folders out.
func (r *report) suppressedTotal() (n int, ok bool) {
	return r.suppressed, !r.limitReached && r.changes == nil && r.unchecked == nil
}

// complete adds what the linter knows about the run, now that it is over. unchecked is its error.
func (r *report) complete(l *linter.Linter, unchecked error) {
	r.suppressed, r.fixPasses, r.changedFiles = l.Suppressed(), l.FixPasses(), l.ChangedFiles()
	r.limitReached = l.MaxIssues > 0 && r.total >= l.MaxIssues // it has no limit when it writes
	r.unchecked = unchecked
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
	if target, err := filepath.EvalSymlinks(ws); err == nil && target != ws && within(cwd, target) {
		return target, true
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
	// visible is set for a terminal, which gets no control characters and one line.
	visible bool
}

func (c *relPaths) of(path string) string {
	if c.set && path == c.raw {
		return c.rel
	}

	c.raw, c.rel, c.set = path, relPath(c.base, path), true
	if c.visible {
		c.rel = strings.ReplaceAll(render.Visible(c.rel), "\n", "␊")
	}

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

var ruleOutputs = sync.OnceValue(func() []ruleOutput {
	table := make([]ruleOutput, rules.RuleIDLimit())

	for id := range table {
		if meta, ok := rules.GetMetadata(uint16(id)); ok && meta.Name != "" {
			table[id] = newRuleOutput(meta.Name)
		} else {
			table[id] = unknownRule
		}
	}

	return table
})

func ruleOut(id uint16) *ruleOutput {
	if outputs := ruleOutputs(); int(id) < len(outputs) {
		return &outputs[id]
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

// sourceFiles serves the lines of the file being written. The linter hands over the files that it
// linted. Others, such as those of a package that the cache had, are read, one at a time.
//
// Issues come sorted, but an edit can refer to any line. Only files with fixes need the line
// index. The texts are valid until it opens another file.
type sourceFiles struct {
	linted linter.Sources
	path   string
	opened int    // how many files it opened
	read   []byte // the file, when it is not a linted one
	text   string
	rest   string // text from line on
	line   int
	starts []int // byte offsets of the beginnings of lines
	edits  []*rules.Edit
}

// use sets the files the linter parsed for the next issues. With the same ones it goes on where it is.
func (s *sourceFiles) use(linted linter.Sources) {
	if len(linted) == len(s.linted) && unsafe.SliceData(linted) == unsafe.SliceData(s.linted) {
		return
	}

	readfile.Free(s.read)
	*s = sourceFiles{linted: linted, opened: s.opened}
}

func (s *sourceFiles) open(path string) {
	readfile.Free(s.read)
	*s = sourceFiles{linted: s.linted, path: path, opened: s.opened + 1}

	var data []byte

	if src := s.linted.Find(path); src != nil {
		data = src.Data
	} else {
		s.read, _ = readfile.File(path) // without it, the issues are shown alone
		data = s.read
	}

	s.text = unsafe.String(unsafe.SliceData(data), len(data))
}

// from returns the text of the file from a line on, or "" when it has no such line or cannot be read.
func (s *sourceFiles) from(path string, line int) string {
	if line < 1 {
		return ""
	}

	if path != s.path {
		s.open(path)
	}

	if s.starts != nil {
		if line > len(s.starts) {
			return ""
		}

		return s.text[s.starts[line-1]:]
	}

	if line < s.line || s.line == 0 {
		s.rest, s.line = s.text, 1
	}

	for ; s.line < line && s.rest != ""; s.line++ {
		end := strings.IndexByte(s.rest, '\n')
		if end < 0 {
			end = len(s.rest) - 1
		}

		s.rest = s.rest[end+1:]
	}

	return s.rest
}

// place is a line of a file that sourceFiles opened. A text kept from it is valid while sourceFiles says
// that the line is at the same place, which is not so for a file that it opened again.
type place struct{ opened, line int }

func (s *sourceFiles) place(path string, line int) place {
	if path != s.path {
		s.open(path)
	}

	return place{s.opened, line}
}

// linesAround has a line of a file and those before and after it, from first to last.
type linesAround struct {
	first, last int
	lines       [frameContextLines + 1 + frameContextLines]string
}

func (s *sourceFiles) linesAround(path string, line int) linesAround {
	around := linesAround{first: max(1, line-frameContextLines)}
	around.last = around.first - 1

	for text := s.from(path, around.first); text != "" && around.last < line+frameContextLines; around.last++ {
		around.lines[around.last+1-around.first], text = cutLine(text)
	}

	return around
}

// cutLine returns the first line of text, without its ending, and what comes after it.
func cutLine(text string) (line, rest string) {
	line, rest, _ = strings.Cut(text, "\n")

	return strings.TrimSuffix(line, "\r"), rest
}
