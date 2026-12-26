package linter

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"sort"
	"strings"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/parallel"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/rules"
)

// lintPackage lints files, a package or one file alone, through the cache when it is on, and
// returns their issues in output order, in dst when they fit, and whether the cache had them.
// path names them there.
func (l *Linter) lintPackage(path string, files []string, first *firstIssues, dst []rules.Issue) (
	issues []rules.Issue, cached bool, err error,
) {
	if l.Cache.enabledForRun() {
		if inputs, err := probePackageInputs(files); err == nil {
			if issues, ok := l.Cache.load(path, inputs, dst); ok {
				first.addAll(issues)
				return issues, true, nil
			}

			// A file that cannot be read is reported below, like one that does not parse.
			if loadPackageSources(inputs) == nil {
				issues, err = l.lintInputs(path, inputs, first)
				return issues, false, err
			}
		}
	}

	pkg, parseIssues := l.parsePackage(files, first)
	first.addAll(parseIssues)

	issues, err = l.analyzePackage(AnalysisParams{parsedPackage: pkg, first: first})
	if err == nil {
		issues, err = l.settleAfterFixes(pkg.pkgPaths, pkg.generated, issues)
	}

	return inOutputOrder(parseIssues, issues), false, err
}

// lintInputs lints a package the cache has no answer for and stores its issues. It always lints
// the whole package, even under a limit, so the entry it stores answers any later run.
func (l *Linter) lintInputs(path string, inputs []packageInput, first *firstIssues) ([]rules.Issue, error) {
	pkg, parseIssues := l.parsePackageInputs(inputs, first)
	if len(pkg.pkgFiles)+len(pkg.generated)+len(parseIssues) == 0 {
		return nil, nil // the limit excluded it
	}

	issues, err := l.analyzePackage(AnalysisParams{parsedPackage: pkg})

	switch {
	case err != nil:
	case len(parseIssues) == 0:
		issues, err = l.saveToCache(path, inputs, issues)
	default:
		// A package with a file that does not parse is never cached.
		issues, err = l.settleAfterFixes(pkg.pkgPaths, pkg.generated, issues)
	}

	issues = inOutputOrder(parseIssues, issues)
	first.addAll(issues)

	return issues, err
}

// inOutputOrder joins the issues of a package. They are already in order unless a file did not
// parse or was fixed.
func inOutputOrder(parseIssues, issues []rules.Issue) []rules.Issue {
	issues = append(parseIssues, issues...)
	if !slices.IsSortedFunc(issues, compareIssues) {
		slices.SortFunc(issues, compareIssues)
	}

	return issues
}

// compareIssues orders issues as the output has them: by path, then by position.
func compareIssues(a, b rules.Issue) int {
	if c := strings.Compare(a.Path, b.Path); c != 0 {
		return c
	}

	return rules.ComparePosition(&a, &b)
}

// analyzePackage lints the files, sources and limits in params with the linter's rules,
// applying fixes when this run may.
func (l *Linter) analyzePackage(params AnalysisParams) ([]rules.Issue, error) {
	params.autofix = l.Write || l.Config.ShouldAutofix()
	params.rules = l.ActiveRules

	return l.Analyze(params)
}

func (l *Linter) analyzePackageReadonly(pkg parsedPackage) ([]rules.Issue, error) {
	return l.Analyze(AnalysisParams{parsedPackage: pkg, rules: l.ActiveRules})
}

// saveToCache stores the issues of inputs. After fixes, those are the issues left in the files
// now on disk; the ones it returns include the fixed ones.
func (l *Linter) saveToCache(path string, inputs []packageInput, issues []rules.Issue) ([]rules.Issue, error) {
	if !l.mutating {
		l.Cache.save(path, inputs, issues)
		return issues, nil
	}

	refreshedInputs, changed, err := reloadPackageInputs(inputs)
	if err != nil {
		return issues, exception.InternalError("could not refresh package inputs after applying fixes: %w", err)
	}

	if !changed {
		l.Cache.save(path, refreshedInputs, issues)
		return issues, nil
	}

	pkg, err := l.parsePackageInputsStrict(refreshedInputs)
	if err != nil {
		return issues, err
	}

	finalIssues, err := l.analyzePackageReadonly(pkg)
	if err != nil {
		return issues, err
	}

	l.Cache.save(path, refreshedInputs, finalIssues)

	return mergeFixedIssues(issues, finalIssues), nil
}

// settleAfterFixes re-lints, read-only, the files of a package that fixes rewrote, so the
// issues left in them point at the code now on disk: a fix can add an import, and gofmt can
// move code. Fixed issues keep the positions where they were found. Runs only when an issue
// was fixed, so read-only runs pay nothing. generated holds the sources of the package's
// generated files, which paths leaves out.
func (l *Linter) settleAfterFixes(paths []string, generated [][]byte, issues []rules.Issue) ([]rules.Issue, error) {
	if !hasFixedIssue(issues) {
		return issues, nil
	}

	inputs, err := loadPackageInputs(paths)
	if err != nil {
		return issues, exception.InternalError("could not reload files after applying fixes: %w", err)
	}

	pkg, err := l.parsePackageInputsStrict(inputs)
	if err != nil {
		return issues, err
	}

	pkg.generated = generated

	fresh, err := l.analyzePackageReadonly(pkg)
	if err != nil {
		return issues, err
	}

	return mergeFixedIssues(issues, fresh), nil
}

func hasFixedIssue(issues []rules.Issue) bool {
	for i := range issues {
		if issues[i].WasFixed() {
			return true
		}
	}

	return false
}

// mergeFixedIssues keeps the fixed issues of the writing pass and every issue of the
// read-only pass over the rewritten code.
func mergeFixedIssues(written, fresh []rules.Issue) []rules.Issue {
	merged := make([]rules.Issue, 0, len(fresh)+issuesPerFileHint)

	for i := range written {
		if written[i].WasFixed() {
			merged = append(merged, written[i])
		}
	}

	return append(merged, fresh...)
}

// parsePackage parses a package's files. Files that do not parse come back as parse-error
// issues; the rest of the package is still linted.
func (l *Linter) parsePackage(paths []string, first *firstIssues) (parsedPackage, []rules.Issue) {
	return l.parseSources(paths, make([][]byte, len(paths)), first)
}

// parsePackageInputs is parsePackage for inputs whose sources are already loaded.
func (l *Linter) parsePackageInputs(inputs []packageInput, first *firstIssues) (parsedPackage, []rules.Issue) {
	paths := make([]string, len(inputs))
	srcs := make([][]byte, len(inputs))

	for i := range inputs {
		paths[i] = inputs[i].Path
		srcs[i] = inputs[i].Src
	}

	return l.parseSources(paths, srcs, first)
}

// readMissing reads the files whose source is nil. errs[i] says why paths[i] could not be read.
func readMissing(paths []string, srcs [][]byte, errs []error) {
	for i := range srcs {
		if srcs[i] != nil {
			continue
		}

		data, err := readfile.Into(nil, paths[i])
		if err != nil {
			errs[i] = err
			continue
		}

		srcs[i] = data
	}
}

// parseSources parses the files of a package, several at a time: one large package (the
// compiler's ssa has 13 MB of Go) would otherwise keep a single worker busy while the others
// sit idle. A nil source is read from disk. Results keep the order of paths. It gives up and
// returns nothing once first excludes the whole package.
func (l *Linter) parseSources(paths []string, srcs [][]byte, first *firstIssues) (parsedPackage, []rules.Issue) {
	n := len(paths)
	fset := token.NewFileSet()
	files := make([]*ast.File, n)
	sups := make([][]rules.Suppression, n)
	errs := make([]error, n)

	readMissing(paths, srcs, errs)

	l.forEachLargestFirst(n, func(i int) int { return len(srcs[i]) }, func(i int) {
		if errs[i] != nil || first.excludes(paths[0]) {
			return
		}

		if !l.lintGenerated && isGenerated(srcs[i]) {
			return
		}

		file, err := l.parseFile(fset, paths[i], srcs[i])
		if err != nil {
			errs[i] = err
			return
		}

		files[i] = file
		sups[i] = rules.ProcessSuppressions(file.Comments, fset, file.Decls, file.Package)
	})

	// The bound only moves down: a file skipped above is still excluded here.
	if first.excludes(paths[0]) {
		return parsedPackage{}, nil
	}

	pkg := newParsedPackage(fset, n)
	var parseIssues []rules.Issue

	for i, path := range paths {
		if errs[i] != nil {
			parseIssues = append(parseIssues, rules.ParseErrorIssues(path, errs[i])...)
			continue
		}

		if files[i] == nil {
			pkg.generated = append(pkg.generated, srcs[i])
			continue
		}

		pkg.add(path, srcs[i], files[i], sups[i])
	}

	return pkg, parseIssues
}

// parallelPackageBytes is the size from which a package's files are parsed and analyzed in
// parallel. Only a few packages are this large, and they are the ones that would otherwise
// finish last with a single worker.
const parallelPackageBytes = 1 << 20

// forEachLargestFirst calls fn for 0..n-1 on up to l.Workers goroutines, starting with the
// largest items so a big file does not end up alone at the tail. It runs inline for small
// packages, one item or one worker.
func (l *Linter) forEachLargestFirst(n int, size func(int) int, fn func(int)) {
	workers := min(l.Workers, n)

	total := 0
	for i := 0; i < n && total < parallelPackageBytes; i++ {
		total += size(i)
	}

	// Small packages gain nothing: the other workers are busy with other packages, and extra
	// goroutines only add contention and live memory.
	if workers <= 1 || total < parallelPackageBytes {
		for i := range n {
			fn(i)
		}

		return
	}

	order := make([]int, n)
	for i := range order {
		order[i] = i
	}

	sort.SliceStable(order, func(a, b int) bool { return size(order[a]) > size(order[b]) })

	parallel.For(workers, n, func(k int) { fn(order[k]) })
}

func (l *Linter) parsePackageInputsStrict(inputs []packageInput) (parsedPackage, error) {
	fset := token.NewFileSet()
	pkg := newParsedPackage(fset, len(inputs))

	for _, input := range inputs {
		if !l.lintGenerated && isGenerated(input.Src) {
			pkg.generated = append(pkg.generated, input.Src)
			continue
		}

		file, err := l.parseFile(fset, input.Path, input.Src)
		if err != nil {
			return parsedPackage{}, exception.InternalError("applied fixes left %q invalid: %w", input.Path, err)
		}

		pkg.add(input.Path, input.Src, file, rules.ProcessSuppressions(file.Comments, fset, file.Decls, file.Package))
	}

	return pkg, nil
}

func reloadPackageInputs(inputs []packageInput) ([]packageInput, bool, error) {
	paths := make([]string, len(inputs))
	for i := range inputs {
		paths[i] = inputs[i].Path
	}

	refreshed, err := loadPackageInputs(paths)
	if err != nil {
		return nil, false, err
	}

	return refreshed, packageInputsChanged(inputs, refreshed), nil
}

func packageInputsChanged(before, after []packageInput) bool {
	if len(before) != len(after) {
		return true
	}

	for i := range before {
		if before[i].Hash != after[i].Hash {
			return true
		}
	}

	return false
}

// parseFile parses one file from its source. Comments only matter to
// suppressions and to the files a fix rewrites, since format.Node drops comments it was not
// given. A run that cannot write skips them in files without a suppression marker: a
// substring search is far cheaper than building every comment group. A generated file that
// is linted keeps its comments, which tell analyzeFile not to offer or apply fixes.
func (l *Linter) parseFile(fset *token.FileSet, path string, src []byte) (*ast.File, error) {
	mode := l.ParseMode
	if l.commentsOnDemand && !bytes.Contains(src, suppressionMarker) && !(l.lintGenerated && isGenerated(src)) {
		mode &^= parser.ParseComments
	}

	return parser.ParseFile(fset, path, src, mode)
}

var suppressionMarker = []byte(rules.SuppressionMarker)
