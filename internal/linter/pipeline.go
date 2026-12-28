package linter

import (
	"bytes"
	"crypto/sha256"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/rules"
)

// cachedPackage is what the cache has for a package. The next one uses its memory again.
type cachedPackage struct {
	inputs []packageInput
	issues []rules.Issue // in output order
}

// openPackage returns a package to lint, or nil when the cache has its issues, which are in cached, and
// none is to be fixed. files are those of the job that the run does not leave out.
func (l *Linter) openPackage(job *packageJob, files []string, first *firstIssues, cached *cachedPackage) *pkg {
	inputs, others, known := l.lookUp(job, files, cached)
	fixes := known && l.mutating && slices.ContainsFunc(cached.issues, l.fixes)

	if known && !fixes && (l.changes == nil || len(cached.issues) == 0) {
		first.addAll(cached.issues)

		for i := range inputs {
			readfile.Free(inputs[i].Src) // it was read only to compare it
		}

		return nil
	}

	p := newPackage(job, files)
	p.first, p.inputs = first, inputs
	cached.inputs = nil // they stay with the package

	for _, f := range p.files {
		f.src = l.changes.Text(f.path)
	}

	switch {
	case !known:
		return p
	case !fixes:
		p.inputs = nil // the cache has the package already
	case !sameText(inputs):
		return p
	}

	// The fixes are for these issues, so the files are not linted to find them again. Those of a file
	// without fixes stay as they are: no fix changes how a variable of another file is used.
	p.known, p.others = true, others

	for i, issues := range issuesByFile(files, cached.issues) {
		f := p.files[i]
		f.issues, f.suppressed, f.depends = slices.Clone(issues), inputs[i].Suppressed, inputs[i].Depends
	}

	return p
}

// lookUp asks the cache for a package. inputs are its files as the cache knows them, nil when it does
// not store it, and known is set when cached has the issues, which can depend on others.
func (l *Linter) lookUp(
	job *packageJob, files []string, cached *cachedPackage,
) (inputs []packageInput, others *otherFiles, known bool) {
	staged := func(path string) bool { return l.changes.Text(path) != nil }

	// The cache is about the files on the disk.
	if !l.Cache.enabledForRun() || l.changes != nil && slices.ContainsFunc(files, staged) {
		return nil, nil, false
	}

	inputs, err := probePackageInputs(cached.inputs[:0], files)
	if err != nil {
		return nil, nil, false // linting the file says why it cannot be read
	}

	cached.inputs = inputs
	cached.issues, others, known = l.Cache.load(job.path, job.entries, inputs, cached.issues[:0])

	// The issues can depend on files next to these, and what is staged can have other ones than the disk.
	return inputs, others, known && (others == nil || l.changes == nil || !l.changes.Staged)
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
// it in the cache. The error is a list, with one for each file that it could not fix.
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

		l.Cache.save(p.job.path, sources{p.inputs, p.others, int(p.goMinor.Load())}, perFile)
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
func suppressedIn(inputs []packageInput) (n int) {
	for i := range inputs {
		n += inputs[i].Suppressed
	}

	return n
}

// refresh updates an input to what the file has now that src was written to it.
func (in *packageInput) refresh(src []byte) error {
	stamp, err := readfile.Stat(in.Path)
	if err != nil {
		return exception.InternalError("could not refresh %q after applying fixes: %w", in.Path, err)
	}

	*in = packageInput{Path: in.Path, Stamp: stamp, Src: src, Hash: sha256.Sum256(src)}

	return nil
}

// parseFile parses one file from its source, with its comments only when they matter: when a rule
// needs them, or for a suppression, as a substring search is far cheaper than building every comment
// group. A generated file that is linted keeps them, as they tell lintTree not to offer fixes.
func (l *Linter) parseFile(fset *token.FileSet, path string, src []byte, comments bool) (*ast.File, error) {
	mode := l.ParseMode
	if !comments && !bytes.Contains(src, suppressionMarker) && !(l.lintGenerated && isGenerated(src)) {
		mode &^= parser.ParseComments
	}

	return parser.ParseFile(fset, path, src, mode)
}

var suppressionMarker = []byte(rules.SuppressionMarker)
