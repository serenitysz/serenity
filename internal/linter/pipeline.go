package linter

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/parallel"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

const (
	// jobsPerWorker keeps the walker this many packages ahead of each worker.
	jobsPerWorker = 2
)

// packageRun is the state the workers of one ProcessPath over a directory share.
type packageRun struct {
	jobs chan PackageJob
	// results receives every package's issues in a run without a limit.
	results chan issueBatch
	// first gathers the issues instead in a run with one. It is nil without a limit.
	first *firstIssues
}

func (l *Linter) ProcessPath(root string) ([]rules.Issue, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, exception.InternalError("could not access %q: %w", root, err)
	}

	if !info.IsDir() {
		return l.processFile(root, info.Size())
	}

	workers := max(l.Workers, 1)
	run := &packageRun{
		jobs:    make(chan PackageJob, workers*jobsPerWorker),
		results: make(chan issueBatch, workers),
	}

	if l.MaxIssues > 0 {
		run.first = newFirstIssues(l.MaxIssues)
	}

	var wg sync.WaitGroup

	if run.first != nil {
		l.startRamp(run, &wg, workers)
	} else {
		for range workers {
			wg.Go(func() {
				for job := range run.jobs {
					l.lintPackage(run, job)
				}
			})
		}
	}

	go func() {
		defer close(run.jobs)
		l.walkPackages(root, run)
	}()

	if run.first != nil {
		wg.Wait()

		return run.first.take(), nil
	}

	go func() {
		wg.Wait()
		close(run.results)
	}()

	return collectAllIssues(run.results, workers)
}

// startRamp starts one worker, and one more for each package linted while the limit is not
// reached, up to workers. A limit often falls in the first packages, and the packages other
// workers would have started by then are wasted CPU. Without that, the workers double with
// every round, so a run that never reaches its limit soon uses all of them.
func (l *Linter) startRamp(run *packageRun, wg *sync.WaitGroup, workers int) {
	var started atomic.Int64
	var work func()

	work = func() {
		for job := range run.jobs {
			l.lintPackage(run, job)

			if started.Load() < int64(workers) && !run.first.reached() && started.Add(1) <= int64(workers) {
				wg.Go(work)
			}
		}
	}

	started.Store(1)
	wg.Go(work)
}

// lintPackage lints one package and hands its issues on.
func (l *Linter) lintPackage(run *packageRun, job PackageJob) {
	// Files come in path order: when the first one is excluded, so is the package.
	if run.first.excludes(job.files[0]) {
		return
	}

	if l.MaxFileSize > 0 {
		job.files = slices.DeleteFunc(job.files, l.tooLarge)
		if len(job.files) == 0 {
			return
		}
	}

	batch, err := l.processPackageJob(job, run.first)

	switch {
	case err != nil:
		render.Warnf("%s  %s", job.dirPath, exception.Message(err))
	case run.first != nil:
		run.first.addRuns(batch.issues)
	case batch.count() > 0:
		run.results <- batch
	}
}

// collectAllIssues gathers every batch, then copies them into one slice of the exact size,
// decoding cached batches straight into it.
func collectAllIssues(results <-chan issueBatch, workers int) ([]rules.Issue, error) {
	batches := make([]issueBatch, 0, workers)
	total := 0

	for batch := range results {
		if batch.count() > 0 {
			batches = append(batches, batch)
			total += batch.count()
		}
	}

	if len(batches) == 1 && batches[0].cached == nil {
		return batches[0].issues, nil
	}

	final := make([]rules.Issue, total)
	starts := make([]int, len(batches))

	for i := 1; i < len(batches); i++ {
		starts[i] = starts[i-1] + batches[i-1].count()
	}

	var damaged atomic.Bool

	parallel.For(workers, len(batches), func(i int) {
		dst := final[starts[i] : starts[i]+batches[i].count()]

		if batches[i].cached == nil {
			copy(dst, batches[i].issues)
		} else if _, ok := decodeCachedIssuesInto(dst, batches[i].cached); !ok {
			damaged.Store(true)
		}
	})

	if damaged.Load() {
		return nil, exception.InternalError("could not decode cached issues")
	}

	return final, nil
}

func (l *Linter) processFile(path string, size int64) ([]rules.Issue, error) {
	if l.MaxFileSize > 0 && size > l.MaxFileSize {
		return nil, nil
	}

	if l.Cache.enabledForRun() {
		return l.processCachedFile(path)

	}

	pkg, parseIssues := l.parsePackage([]string{path}, nil)
	if len(parseIssues) > 0 {
		return l.limitFileIssues(parseIssues), nil
	}

	issues, err := l.analyzePackage(AnalysisParams{parsedPackage: pkg})
	if err != nil {
		return issues, err
	}

	issues, err = l.settleAfterFixes([]string{path}, nil, issues)

	return l.limitFileIssues(issues), err
}

// processCachedFile lints one file through the cache: it returns the stored issues when the
// file is unchanged, and stores the new ones otherwise.
func (l *Linter) processCachedFile(path string) ([]rules.Issue, error) {
	inputs, err := probePackageInputs([]string{path})
	if err != nil {
		return nil, exception.InternalError("could not inspect %q: %w", path, err)
	}

	if cached, ok := l.Cache.load(inputs); ok {
		return l.limitFileIssues(cached), nil
	}

	if err := loadPackageSources(inputs); err != nil {
		return nil, exception.InternalError("could not read %q: %w", path, err)
	}

	pkg, parseIssues := l.parsePackageInputs(inputs, nil)
	if len(parseIssues) > 0 {
		return l.limitFileIssues(parseIssues), nil
	}

	issues, err := l.analyzePackage(AnalysisParams{parsedPackage: pkg})
	if err != nil {
		return nil, err
	}

	issues, err = l.refreshCacheForInputs(inputs, issues)
	if err != nil {
		return nil, err
	}

	return l.limitFileIssues(issues), nil
}

// limitFileIssues cuts the issues of a single-file run to --max-issues. They are sorted by
// position, so the first ones in the file stay.
func (l *Linter) limitFileIssues(issues []rules.Issue) []rules.Issue {
	if l.MaxIssues <= 0 || len(issues) <= l.MaxIssues {
		return issues
	}

	return issues[:l.MaxIssues]
}

func (l *Linter) processPackageJob(job PackageJob, first *firstIssues) (issueBatch, error) {
	if l.Cache.enabledForRun() {
		return l.processCachedPackageJob(job, first)
	}

	pkg, parseIssues := l.parsePackage(job.files, first)
	if len(pkg.pkgFiles) == 0 {
		return issueBatch{issues: parseIssues}, nil
	}

	issues, err := l.analyzePackage(AnalysisParams{parsedPackage: pkg, first: first})
	if err != nil {
		return issueBatch{}, err
	}

	issues, err = l.settleAfterFixes(pkg.pkgPaths, pkg.generated, issues)
	if err != nil {
		return issueBatch{}, err
	}

	if len(parseIssues) > 0 {
		issues = append(parseIssues, issues...)
	}

	return issueBatch{issues: issues}, nil
}

// processCachedPackageJob is processPackageJob through the cache. It always lints the whole
// package, even under a limit, so the entry it stores answers any later run.
func (l *Linter) processCachedPackageJob(job PackageJob, first *firstIssues) (issueBatch, error) {
	inputs, err := probePackageInputs(job.files)
	if err != nil {
		return issueBatch{}, exception.InternalError("could not inspect package inputs in %q: %w", job.dirPath, err)
	}

	if first == nil {
		if cached, ok := l.Cache.loadRaw(inputs); ok {
			return issueBatch{cached: cached}, nil
		}
	} else if cached, ok := l.Cache.load(inputs); ok {
		return issueBatch{issues: cached}, nil
	}

	if err := loadPackageSources(inputs); err != nil {
		return issueBatch{}, exception.InternalError("could not read package sources in %q: %w", job.dirPath, err)
	}

	pkg, parseIssues := l.parsePackageInputs(inputs, first)
	if len(pkg.pkgFiles) == 0 {
		// Only generated files: remember it, so the next run does not read them.
		if len(pkg.generated) > 0 && len(parseIssues) == 0 {
			_ = l.Cache.save(inputs, nil)
		}

		return issueBatch{issues: parseIssues}, nil
	}

	issues, err := l.analyzePackage(AnalysisParams{parsedPackage: pkg})
	if err != nil {
		return issueBatch{}, err
	}

	if len(parseIssues) == 0 {
		issues, err = l.refreshCacheForInputs(inputs, issues)
	} else {
		// A package with a file that does not parse is never cached.
		issues, err = l.settleAfterFixes(pkg.pkgPaths, pkg.generated, issues)
		issues = append(parseIssues, issues...)
	}

	if err != nil {
		return issueBatch{}, err
	}

	return issueBatch{issues: issues}, nil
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

func (l *Linter) refreshCacheForInputs(inputs []packageInput, issues []rules.Issue) ([]rules.Issue, error) {
	if !l.Cache.enabledForRun() || len(inputs) == 0 {
		return issues, nil
	}

	if !l.Cache.mutating {
		_ = l.Cache.save(inputs, issues)
		return issues, nil
	}

	refreshedInputs, changed, err := reloadPackageInputs(inputs)
	if err != nil {
		return issues, exception.InternalError("could not refresh package inputs after applying fixes: %w", err)
	}

	if !changed {
		_ = l.Cache.save(refreshedInputs, issues)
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

	_ = l.Cache.save(refreshedInputs, finalIssues)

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

// walkPackages sends one job per directory under root that holds Go files, depth first. A
// directory it cannot read is skipped, and so is one the issue limit already excludes.
func (l *Linter) walkPackages(root string, run *packageRun) {
	w := packageWalker{l: l, root: root, run: run}
	w.walk(root)
}

type packageWalker struct {
	l    *Linter
	root string
	run  *packageRun
}

// walk sends the job of dir, then walks its subdirectories.
func (w *packageWalker) walk(dir string) {
	if w.run.first.excludesDir(dir) {
		return
	}

	entries, err := os.ReadDir(dir)
	if err != nil || (dir != w.root && isNestedModule(entries)) {
		return
	}

	job, dirs := w.scan(dir, entries)
	if len(job.files) > 0 {
		w.run.jobs <- job
	}

	for _, subdir := range dirs {
		w.walk(subdir)
	}
}

// scan splits the entries of dir into the job of its Go files and the subdirectories to walk.
func (w *packageWalker) scan(dir string, entries []os.DirEntry) (PackageJob, []string) {
	files := make([]string, 0, len(entries))
	var dirs []string

	for _, entry := range entries {
		name := entry.Name()

		switch {
		case entry.IsDir():
			if !skipDir(name) {
				dirs = append(dirs, filepath.Join(dir, name))
			}
		case strings.HasSuffix(name, ".go") && !ignoredByGo(name):
			files = append(files, filepath.Join(dir, name))
		}
	}

	return PackageJob{dirPath: dir, files: files}, dirs
}

// tooLarge reports whether a file is over --max-file-size.
func (l *Linter) tooLarge(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Size() > l.MaxFileSize
}

// skipDir reports whether walking a directory tree leaves out the directory name, as the go
// command does for ./...: vendor, testdata, and names starting with "." or "_".
func skipDir(name string) bool {
	return name == "vendor" || name == "testdata" || ignoredByGo(name)
}

// ignoredByGo reports whether the go command ignores a file or directory by its name.
func ignoredByGo(name string) bool {
	return name[0] == '.' || name[0] == '_'
}

// isNestedModule reports whether a directory below the walked root holds its own go.mod: it is
// another module, which ./... does not enter.
func isNestedModule(entries []os.DirEntry) bool {
	for _, entry := range entries {
		if entry.Name() == "go.mod" && !entry.IsDir() {
			return true
		}
	}

	return false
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
		if before[i].NormalizedPath != after[i].NormalizedPath || before[i].Hash != after[i].Hash {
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
