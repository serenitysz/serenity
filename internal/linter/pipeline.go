package linter

import (
	"bytes"
	"crypto/sha256"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

// cachedIssues are the issues that the cache has for a package, in output order.
type cachedIssues struct {
	issues []rules.Issue
	// suppressed is how many issues comments suppress.
	suppressed int
}

// openPackage returns a package to lint, or its issues when the cache has them and none is to be fixed.
// They are in dst when they fit. files are those of the job that the run does not leave out.
func (l *Linter) openPackage(
	job *packageJob, files []string, first *firstIssues, dst []rules.Issue,
) (p *pkg, hit *cachedIssues) {
	var (
		inputs []packageInput
		issues []rules.Issue
		ok     bool
	)

	if l.Cache.enabledForRun() {
		var err error
		if inputs, err = probePackageInputs(files); err != nil {
			inputs = nil // linting the file says why it cannot be read
		} else {
			issues, ok = l.Cache.load(job.path, inputs, dst)
		}
	}

	if ok && !(l.mutating && slices.ContainsFunc(issues, l.fixes)) {
		first.addAll(issues)
		return nil, &cachedIssues{issues: issues, suppressed: suppressedIn(inputs)}
	}

	p = newPackage(job, files)
	p.first, p.inputs, p.known = first, inputs, ok

	if inputs != nil {
		p.largestFirst()
	}

	if ok {
		// The fixes are for these issues, so the files are not linted to find them again.
		for i, issues := range issuesByFile(files, issues) {
			p.files[i].issues, p.files[i].suppressed = slices.Clone(issues), inputs[i].Suppressed
			p.known = p.known && l.canFix(&inputs[i], issues)
		}
	}

	return p, nil
}

// canFix reports whether a file is still the one that the cache has these issues for, when some of
// them are to be fixed. The cache trusts its stamps, but a fix must not go into another text.
func (l *Linter) canFix(input *packageInput, issues []rules.Issue) bool {
	if !slices.ContainsFunc(issues, l.fixes) {
		return true
	}

	hash := input.Hash

	return loadSourceIntoInput(input) == nil && input.Hash == hash
}

// closePackage settles a package whose files are all linted, fixes it if the run does, and stores
// it in the cache.
func (l *Linter) closePackage(p *pkg) error {
	if !p.known {
		l.settle(p)
	}

	if l.mutating {
		if err := l.applyFixes(p); err != nil {
			return err // @serenity-ignore error-not-wrapped: they are CLI errors already
		}
	}

	if p.inputs != nil && p.complete() {
		perFile := make([][]rules.Issue, len(p.files))

		for i, f := range p.files {
			perFile[i] = f.issues
			p.inputs[i].Suppressed, p.inputs[i].Waits = f.suppressed, len(f.waiting) > 0
		}

		l.Cache.save(p.job.path, p.inputs, perFile, p.others)
	}

	return nil
}

// fixedAndLeft returns the issues that fixes solved, where they were found, and those that are
// left, in output order.
func (p *pkg) fixedAndLeft() []rules.Issue {
	var issues []rules.Issue

	for _, f := range p.files {
		start := len(issues)

		if f.fix != nil {
			issues = append(issues, f.fix.issues...)
		}

		issues = append(issues, f.issues...)

		if f.fix != nil {
			rules.SortByPosition(issues[start:])
		}
	}

	return issues
}

// issuesByFile splits the issues of a package, which are in the order of its files.
func issuesByFile(paths []string, issues []rules.Issue) [][]rules.Issue {
	perFile := make([][]rules.Issue, len(paths))

	for i, path := range paths {
		n := 0
		for n < len(issues) && issues[n].Path == path {
			n++
		}

		perFile[i], issues = issues[:n:n], issues[n:]
	}

	return perFile
}

// suppressedIn is how many issues comments suppress in the files.
func suppressedIn(inputs []packageInput) int {
	n := 0
	for i := range inputs {
		n += inputs[i].Suppressed
	}

	return n
}

// refresh updates an input to what the file has now that src was written to it.
func (in *packageInput) refresh(src []byte) error {
	info, err := os.Stat(in.Path)
	if err != nil {
		return exception.InternalError("could not refresh %q after applying fixes: %w", in.Path, err)
	}

	*in = packageProbeFromInfo(in.Path, info)
	in.Src, in.Hash = src, sha256.Sum256(src)

	return nil
}

// parseFile parses one file from its source, with its comments only when they matter: a
// substring search for a suppression is far cheaper than building every comment group. A
// generated file that is linted keeps them, as they tell lintTree not to offer fixes.
func (l *Linter) parseFile(fset *token.FileSet, path string, src []byte) (*ast.File, error) {
	mode := l.ParseMode
	if !bytes.Contains(src, suppressionMarker) && !(l.lintGenerated && isGenerated(src)) {
		mode &^= parser.ParseComments
	}

	return parser.ParseFile(fset, path, src, mode)
}

var suppressionMarker = []byte(rules.SuppressionMarker)
