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
	p = newPackage(job, files)
	p.first = first

	onDisk := true

	for _, f := range p.files {
		f.src = l.changes.Text(f.path)
		onDisk = onDisk && f.src == nil
	}

	// The cache is about the files on the disk.
	if !onDisk || !l.Cache.enabledForRun() {
		return p, nil
	}

	inputs, err := probePackageInputs(files)
	if err != nil {
		return p, nil // linting the file says why it cannot be read
	}

	p.inputs = inputs

	issues, others, ok := l.Cache.load(job.path, inputs, dst)

	// The issues can depend on files next to these, and what is staged can have other ones than the disk.
	if !ok || others != nil && l.changes != nil && l.changes.Staged {
		return p, nil
	}

	fixes := l.mutating && slices.ContainsFunc(issues, l.fixes)

	if !fixes && (l.changes == nil || len(issues) == 0) {
		first.addAll(issues)
		return nil, &cachedIssues{issues: issues, suppressed: suppressedIn(inputs)}
	}

	switch {
	case !fixes:
		p.inputs = nil // the cache has the package already
	case !sameText(inputs):
		return p, nil
	}

	// The fixes are for these issues, so the files are not linted to find them again. Those of a file
	// without fixes stay as they are: no fix changes how a variable of another file is used.
	p.known, p.others = true, others

	for i, issues := range issuesByFile(files, issues) {
		f := p.files[i]
		f.issues, f.suppressed, f.depends = slices.Clone(issues), inputs[i].Suppressed, inputs[i].Depends
	}

	return p, nil
}

// sameText reports whether the files still have the text that the cache has the issues for. It
// trusts their stamps, but a fix must not go into another text.
func sameText(inputs []packageInput) bool {
	for i := range inputs {
		if hash := inputs[i].Hash; loadSourceIntoInput(&inputs[i]) != nil || inputs[i].Hash != hash {
			return false
		}
	}

	return true
}

// closePackage settles a package whose files are all linted, fixes it if the run does, and stores
// it in the cache.
func (l *Linter) closePackage(p *pkg) error {
	l.settle(p)
	l.markOld(p)

	if l.mutating {
		if err := l.applyFixes(p); err != nil {
			return err // @serenity-ignore no-unwrapped-errors: they are CLI errors already
		}
	}

	if p.inputs != nil && p.complete() {
		perFile := make([][]rules.Issue, len(p.files))

		for i, f := range p.files {
			perFile[i] = f.issues
			p.inputs[i].Suppressed, p.inputs[i].Depends = f.suppressed, f.depends
		}

		l.Cache.save(p.job.path, p.inputs, perFile, p.others)
	}

	return nil
}

// fixedAndLeft returns the issues that fixes solved, where they were found, and those that are
// left, in output order, without the old ones.
func (p *pkg) fixedAndLeft() []rules.Issue {
	var issues []rules.Issue

	for _, f := range p.files {
		start := len(issues)

		if f.fix != nil {
			issues = append(issues, f.fix.issues...)
		}

		for _, issue := range f.issues {
			if issue.Flags&rules.IssueOldFlag == 0 {
				issues = append(issues, issue)
			}
		}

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
