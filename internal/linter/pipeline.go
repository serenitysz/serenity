package linter

import (
	"bytes"
	"crypto/sha256"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/parallel"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/rules"
)

// linted is a package's issues, in output order.
type linted struct {
	issues []rules.Issue
	// sources are the files that were parsed. There are none in a run that fixes files, or
	// when the cache had the issues.
	sources Sources
	cached  bool
	// suppressed is how many issues comments suppress.
	suppressed int
}

// lintPackage lints files, a package or one file alone, through the cache when it is on. path
// names them there. The issues are in dst when they fit.
func (l *Linter) lintPackage(path string, files []string, first *firstIssues, dst []rules.Issue) (linted, error) {
	if l.Cache.enabledForRun() {
		if inputs, err := probePackageInputs(files); err == nil {
			issues, ok := l.Cache.load(path, inputs, dst)
			toFix := ok && l.mutating && slices.ContainsFunc(issues, l.fixes)

			if ok && !toFix {
				first.addAll(issues)
				return linted{issues: issues, cached: true, suppressed: suppressedIn(inputs)}, nil
			}

			if !toFix {
				issues = nil
			}

			// A file that cannot be read is reported below, like one that does not parse.
			if loadPackageSources(inputs) == nil {
				return l.lintInputs(cachedPackage{path: path, inputs: inputs, known: issues}, first, dst)
			}
		}
	}

	pkg, parseIssues := l.parsePackage(files, first)
	first.addAll(parseIssues)

	issues := l.analyzePackage(&pkg, first, dst)
	if !l.mutating {
		return linted{
			issues: inOutputOrder(parseIssues, issues), sources: pkg.sources(), suppressed: pkg.suppressed(),
		}, nil
	}

	issues, _, _, err := l.applyFixes(&pkg, issues)

	return linted{issues: inOutputOrder(parseIssues, issues), suppressed: pkg.suppressed()}, err
}

// cachedPackage is a package that this run stores in the cache.
type cachedPackage struct {
	path   string
	inputs []packageInput
	// known are the issues that the cache has, when some of them are to be fixed.
	known []rules.Issue
}

// lintInputs lints a package the cache has no answer for and stores its issues. It always lints
// the whole package, even under a limit, so the entry it stores answers any later run.
func (l *Linter) lintInputs(job cachedPackage, first *firstIssues, dst []rules.Issue) (linted, error) {
	path, inputs := job.path, job.inputs

	pkg, parseIssues := l.parsePackageInputs(inputs, first)
	if len(pkg.pkgFiles)+len(pkg.generated)+len(parseIssues) == 0 {
		return linted{}, nil // the limit excluded it
	}

	issues := job.known
	if issues == nil {
		issues = l.analyzePackage(&pkg, nil, dst)
	} else {
		l.recall(&pkg, inputs)
	}

	left := issues

	var err error

	if l.mutating {
		var done []*fixed

		issues, left, done, err = l.applyFixes(&pkg, issues)
		if err == nil {
			err = refreshInputs(inputs, pkg.pkgPaths, done)
		}
	}

	// A package with a file that does not parse is never cached, nor is one that needed a file
	// that could not be read.
	if err == nil && len(parseIssues) == 0 && (pkg.others == nil || !pkg.others.incomplete) {
		pkg.eachSuppressions(inputs, func(sups *rules.Suppressions, input *packageInput) { input.Suppressed = sups.Hidden })
		l.Cache.save(path, inputs, left, pkg.others)
	}

	out := linted{issues: inOutputOrder(parseIssues, issues), suppressed: pkg.suppressed()}
	first.addAll(out.issues)

	if !l.mutating {
		out.sources = pkg.sources()
	}

	return out, err
}

// inOutputOrder joins the issues of a package. They are already in order unless a file did not
// parse or was fixed.
func inOutputOrder(parseIssues, issues []rules.Issue) []rules.Issue {
	if len(parseIssues) > 0 {
		issues = append(parseIssues, issues...)
	}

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

// analyzePackage lints pkg with the linter's rules, without fixes, as Analyze does.
func (l *Linter) analyzePackage(pkg *parsedPackage, first *firstIssues, dst []rules.Issue) []rules.Issue {
	params := AnalysisParams{parsedPackage: *pkg, rules: l.ActiveRules, first: first}
	params.candidates, pkg.others = findConstCandidates(params)
	pkg.candidates = params.candidates

	return l.Analyze(params, dst)
}

// recall gives pkg what analyzing it would, besides the issues, which the cache has.
func (l *Linter) recall(pkg *parsedPackage, inputs []packageInput) {
	pkg.candidates, pkg.others = findConstCandidates(AnalysisParams{parsedPackage: *pkg, rules: l.ActiveRules})

	pkg.eachSuppressions(inputs, func(sups *rules.Suppressions, input *packageInput) { sups.Hidden = input.Suppressed })
}

// eachSuppressions calls fn with the suppressions of each file of the package that has any.
// inputs are its files, parsed or not, in the same order.
func (p *parsedPackage) eachSuppressions(inputs []packageInput, fn func(*rules.Suppressions, *packageInput)) {
	at := 0

	for i, path := range p.pkgPaths {
		for inputs[at].Path != path {
			at++
		}

		if p.pkgSups[i] != nil {
			fn(p.pkgSups[i], &inputs[at])
		}
	}
}

// suppressedIn is how many issues comments suppress in the files.
func suppressedIn(inputs []packageInput) int {
	n := 0
	for i := range inputs {
		n += inputs[i].Suppressed
	}

	return n
}

// refreshInputs updates the inputs of the files that fixes rewrote. paths are those of the
// files that done indexes.
func refreshInputs(inputs []packageInput, paths []string, done []*fixed) error {
	for _, f := range done {
		i := slices.IndexFunc(inputs, func(in packageInput) bool { return in.Path == paths[f.index] })

		info, err := os.Stat(inputs[i].Path)
		if err != nil {
			return exception.InternalError("could not refresh %q after applying fixes: %w", inputs[i].Path, err)
		}

		inputs[i] = packageProbeFromInfo(inputs[i].Path, info)
		inputs[i].Src, inputs[i].Hash = f.src, sha256.Sum256(f.src)
	}

	return nil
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
	sups := make([]*rules.Suppressions, n)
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
		sups[i] = rules.ParseSuppressions(file, fset, srcs[i])
	})

	// The bound only moves down: a file skipped above is still excluded here.
	if first.excludes(paths[0]) {
		return parsedPackage{}, nil
	}

	pkg := newParsedPackage(fset, n)
	pkg.paths = paths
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

// splits reports whether n items are worth more than one goroutine. Small packages gain
// nothing: the other workers are busy with other packages, and extra goroutines only add
// contention and live memory.
func (l *Linter) splits(n int, size func(int) int) bool {
	if min(l.Workers, n) <= 1 {
		return false
	}

	total := 0
	for i := 0; i < n && total < parallelPackageBytes; i++ {
		total += size(i)
	}

	return total >= parallelPackageBytes
}

// forEachLargestFirst calls fn for 0..n-1 on up to l.Workers goroutines, starting with the
// largest items so a big file does not end up alone at the tail. It runs inline for small
// packages, one item or one worker.
func (l *Linter) forEachLargestFirst(n int, size func(int) int, fn func(int)) {
	if !l.splits(n, size) {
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

	parallel.For(min(l.Workers, n), n, func(k int) { fn(order[k]) })
}

// parseFile parses one file from its source, with its comments only when they matter: a
// substring search for a suppression is far cheaper than building every comment group, and
// fixFile parses the files it rewrites again. A generated file that is linted keeps them, as
// they tell analyzeFile not to offer fixes.
func (l *Linter) parseFile(fset *token.FileSet, path string, src []byte) (*ast.File, error) {
	mode := l.ParseMode
	if !bytes.Contains(src, suppressionMarker) && !(l.lintGenerated && isGenerated(src)) {
		mode &^= parser.ParseComments
	}

	return parser.ParseFile(fset, path, src, mode)
}

var suppressionMarker = []byte(rules.SuppressionMarker)
