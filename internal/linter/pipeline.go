package linter

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

const (
	// jobsPerWorker keeps the walker this many packages ahead of each worker.
	jobsPerWorker = 2
	// issuesHint is the starting capacity for a run's issues.
	issuesHint = 128
)

// packageRun is the state the workers of one ProcessPath over a directory share.
type packageRun struct {
	done     chan struct{}
	jobs     chan PackageJob
	results  chan issueBatch
	stopOnce sync.Once
	// total counts the issues found so far, for --max-issues.
	total int64
}

func (r *packageRun) stop() {
	r.stopOnce.Do(func() { close(r.done) })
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
		done:    make(chan struct{}),
		jobs:    make(chan PackageJob, workers*jobsPerWorker),
		results: make(chan issueBatch, workers),
	}

	var wg sync.WaitGroup

	wg.Add(workers)

	for range workers {
		go func() {
			defer wg.Done()
			l.lintPackages(run)
		}()
	}

	go func() {
		defer close(run.jobs)
		l.walkPackages(root, run.done, func(job PackageJob) bool {
			select {
			case run.jobs <- job:
				return true
			case <-run.done:
				return false
			}
		})
	}()

	go func() {
		wg.Wait()
		close(run.results)
	}()

	if l.MaxIssues > 0 {
		return l.collectFirstIssues(run), nil
	}

	return collectAllIssues(run.results, workers)
}

// lintPackages is one worker: it lints packages until the jobs run out or the run stops.
func (l *Linter) lintPackages(run *packageRun) {
	for {
		select {
		case <-run.done:
			return
		case job, ok := <-run.jobs:
			if !ok || !l.lintPackage(run, job) {
				return
			}
		}
	}
}

// lintPackage lints one package and hands its issues on. It reports whether the worker
// should go on: not once the run stopped or this package reached --max-issues.
func (l *Linter) lintPackage(run *packageRun, job PackageJob) bool {
	batch, err := l.processPackageJob(job, &run.total)
	if err != nil {
		render.Warnf("%s  %s", job.dirPath, exception.Message(err))
		return true
	}

	if batch.count() == 0 {
		return true
	}

	reachedLimit := l.MaxIssues > 0 && int(atomic.AddInt64(&run.total, int64(batch.count()))) >= l.MaxIssues

	select {
	case run.results <- batch:
		if reachedLimit {
			run.stop()
			return false
		}

		return true
	case <-run.done:
		return false
	}
}

// collectFirstIssues keeps the first --max-issues issues the workers send and stops the run
// once it has them.
func (l *Linter) collectFirstIssues(run *packageRun) []rules.Issue {
	final := make([]rules.Issue, 0, min(issuesHint, l.MaxIssues))

	for batch := range run.results {
		remaining := l.MaxIssues - len(final)
		if remaining <= 0 {
			run.stop()
			break
		}

		if len(batch.issues) > remaining {
			final = append(final, batch.issues[:remaining]...)
			run.stop()
			break
		}

		final = append(final, batch.issues...)
	}

	return final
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
	offset := 0

	for _, batch := range batches {
		if batch.cached == nil {
			offset += copy(final[offset:], batch.issues)
			continue
		}

		n, ok := decodeCachedIssuesInto(final[offset:offset+batch.cached.issueCount], batch.cached)
		if !ok {
			return nil, exception.InternalError("could not decode cached issues")
		}

		offset += n
	}

	return final[:offset], nil
}

func (l *Linter) processFile(path string, size int64) ([]rules.Issue, error) {
	if l.MaxFileSize > 0 && size > l.MaxFileSize {
		return nil, nil
	}

	if l.Cache.enabledForRun() {
		return l.processCachedFile(path)

	}

	src, err := os.ReadFile(path)
	if err != nil {
		return rules.ParseErrorIssues(path, err), nil
	}

	if !l.lintGenerated && isGenerated(src) {
		return nil, nil
	}

	fset := token.NewFileSet()
	file, err := l.parseFile(fset, path, src)
	if err != nil {
		return rules.ParseErrorIssues(path, err), nil
	}

	issues, err := l.analyzePackage(AnalysisParams{
		pkgFiles: []*ast.File{file},
		pkgPaths: []string{path},
		fset:     fset,
		suppressions: map[string][]rules.Suppression{
			path: rules.ProcessSuppressions(file.Comments, fset, file.Decls, file.Package),
		},
		maxIssues:  l.MaxIssues,
		shouldStop: l.stopAt(),
	})
	if err != nil {
		return issues, err
	}

	return l.settleAfterFixes([]string{path}, nil, issues)
}

// processCachedFile lints one file through the cache: it returns the stored issues when the
// file is unchanged, and stores the new ones otherwise.
func (l *Linter) processCachedFile(path string) ([]rules.Issue, error) {
	inputs, err := probePackageInputs([]string{path})
	if err != nil {
		return nil, exception.InternalError("could not inspect %q: %w", path, err)
	}

	if cached, ok := l.Cache.load(inputs, l.MaxIssues); ok {
		if l.MaxIssues > 0 {
			return truncateIssues(cached, l.MaxIssues), nil
		}

		return cached, nil
	}

	if err := loadPackageSources(inputs); err != nil {
		return nil, exception.InternalError("could not read %q: %w", path, err)
	}

	if !l.lintGenerated && isGenerated(inputs[0].Src) {
		_ = l.Cache.save(inputs, nil)
		return nil, nil
	}

	fset := token.NewFileSet()
	file, err := l.parseFile(fset, path, inputs[0].Src)
	if err != nil {
		return rules.ParseErrorIssues(path, err), nil
	}

	issues, err := l.analyzePackage(AnalysisParams{
		pkgFiles: []*ast.File{file},
		pkgPaths: []string{path},
		fset:     fset,
		suppressions: map[string][]rules.Suppression{
			path: rules.ProcessSuppressions(file.Comments, fset, file.Decls, file.Package),
		},
	})
	if err != nil {
		return nil, err
	}

	issues, err = l.refreshCacheForInputs(inputs, issues)
	if err != nil {
		return nil, err
	}

	if l.MaxIssues > 0 {
		return truncateIssues(issues, l.MaxIssues), nil
	}

	return issues, nil
}

func (l *Linter) processPackageJob(job PackageJob, totalIssues *int64) (issueBatch, error) {
	if l.MaxIssues > 0 && atomic.LoadInt64(totalIssues) >= int64(l.MaxIssues) {
		return issueBatch{}, nil
	}

	if l.Cache.enabledForRun() {
		return l.processCachedPackageJob(job, totalIssues)
	}

	inputs, generated := l.dropGenerated(readInputs(job.files))

	pkgFiles, pkgPaths, fset, suppressions, parseIssues := l.parsePackageInputs(inputs)
	if len(pkgFiles) == 0 {
		return issueBatch{issues: l.limitIssuesByTotal(parseIssues, totalIssues)}, nil
	}

	var shouldStop func(int) bool
	if l.MaxIssues > 0 {
		shouldStop = func(current int) bool {
			return int(atomic.LoadInt64(totalIssues))+current >= l.MaxIssues
		}
	}

	issues, err := l.analyzePackage(AnalysisParams{
		pkgFiles:     pkgFiles,
		pkgPaths:     pkgPaths,
		fset:         fset,
		suppressions: suppressions,
		generated:    generated,
		maxIssues:    l.issueBudgetFromTotal(totalIssues),
		shouldStop:   shouldStop,
	})
	if err != nil {
		return issueBatch{}, err
	}

	issues, err = l.settleAfterFixes(pkgPaths, generated, issues)
	if err != nil {
		return issueBatch{}, err
	}

	if len(parseIssues) > 0 {
		issues = l.limitIssuesByTotal(append(parseIssues, issues...), totalIssues)
	}

	return issueBatch{issues: issues}, nil
}

func (l *Linter) processCachedPackageJob(job PackageJob, totalIssues *int64) (issueBatch, error) {
	inputs := job.inputs
	if len(inputs) == 0 {
		var err error
		inputs, err = probePackageInputs(job.files)
		if err != nil {
			return issueBatch{}, exception.InternalError("could not inspect package inputs in %q: %w", job.dirPath, err)
		}
	}

	if l.MaxIssues <= 0 {
		if cached, ok := l.Cache.loadRaw(inputs); ok {
			return issueBatch{cached: cached}, nil
		}
	} else if cached, ok := l.Cache.load(inputs, l.issueBudgetFromTotal(totalIssues)); ok {
		return issueBatch{issues: l.limitIssuesByTotal(cached, totalIssues)}, nil
	}

	if err := loadPackageSources(inputs); err != nil {
		return issueBatch{}, exception.InternalError("could not read package sources in %q: %w", job.dirPath, err)
	}

	linted, generated := l.dropGenerated(inputs)
	if len(linted) == 0 {
		_ = l.Cache.save(inputs, nil)
		return issueBatch{}, nil
	}

	pkgFiles, pkgPaths, fset, suppressions, parseIssues := l.parsePackageInputs(linted)
	if len(pkgFiles) == 0 {
		return issueBatch{issues: l.limitIssuesByTotal(parseIssues, totalIssues)}, nil
	}

	issues, err := l.analyzePackage(AnalysisParams{
		pkgFiles:     pkgFiles,
		pkgPaths:     pkgPaths,
		fset:         fset,
		suppressions: suppressions,
		generated:    generated,
	})
	if err != nil {
		return issueBatch{}, err
	}

	if len(parseIssues) == 0 {
		issues, err = l.refreshCacheForInputs(inputs, issues)
	} else {
		// A package with a file that does not parse is never cached.
		issues, err = l.settleAfterFixes(pkgPaths, generated, issues)
		issues = append(parseIssues, issues...)
	}

	if err != nil {
		return issueBatch{}, err
	}

	return issueBatch{issues: l.limitIssuesByTotal(issues, totalIssues)}, nil
}

// analyzePackage lints the files, sources and limits in params with the linter's rules,
// applying fixes when this run may.
func (l *Linter) analyzePackage(params AnalysisParams) ([]rules.Issue, error) {
	params.autofix = l.Write || l.Config.ShouldAutofix()
	params.rules = l.ActiveRules

	return l.Analyze(params)
}

// relintPackage lints files that fixes rewrote again, without fixing anything. generated
// holds the sources of the package's generated files.
func (l *Linter) relintPackage(inputs []packageInput, generated [][]byte) ([]rules.Issue, error) {
	pkgFiles, pkgPaths, fset, suppressions, err := l.parsePackageInputsStrict(inputs)
	if err != nil {
		return nil, err
	}

	return l.Analyze(AnalysisParams{
		pkgFiles:     pkgFiles,
		pkgPaths:     pkgPaths,
		fset:         fset,
		rules:        l.ActiveRules,
		suppressions: suppressions,
		generated:    generated,
	})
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

	finalIssues, err := l.relintPackage(l.dropGenerated(refreshedInputs))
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

	fresh, err := l.relintPackage(inputs, generated)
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

// parsePackageInputs parses a package's files. Files that do not parse come back as
// parse-error issues; the rest of the package is still linted.
func (l *Linter) parsePackageInputs(inputs []packageInput) (
	[]*ast.File, []string, *token.FileSet, map[string][]rules.Suppression, []rules.Issue,
) {
	paths := make([]string, len(inputs))
	srcs := make([][]byte, len(inputs))

	for i := range inputs {
		paths[i] = inputs[i].Path
		srcs[i] = inputs[i].Src
	}

	return l.parseSources(paths, srcs)
}

// parseSources parses the files of a package, several at a time: one large package (the
// compiler's ssa has 13 MB of Go) would otherwise keep a single worker busy while the others
// sit idle. A nil source is read from disk. Results keep the order of paths.
func (l *Linter) parseSources(paths []string, srcs [][]byte) (
	[]*ast.File, []string, *token.FileSet, map[string][]rules.Suppression, []rules.Issue,
) {
	n := len(paths)
	fset := token.NewFileSet()
	files := make([]*ast.File, n)
	sups := make([][]rules.Suppression, n)
	errs := make([]error, n)

	for i := range srcs {
		if srcs[i] != nil {
			continue
		}

		data, err := os.ReadFile(paths[i])
		if err != nil {
			errs[i] = err
			continue
		}

		srcs[i] = data
	}

	l.forEachLargestFirst(n, func(i int) int { return len(srcs[i]) }, func(i int) {
		if errs[i] != nil {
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

	pkgFiles := make([]*ast.File, 0, n)
	pkgPaths := make([]string, 0, n)
	suppressions := make(map[string][]rules.Suppression, n)
	var parseIssues []rules.Issue

	for i, path := range paths {
		if errs[i] != nil {
			parseIssues = append(parseIssues, rules.ParseErrorIssues(path, errs[i])...)
			continue
		}

		suppressions[path] = sups[i]
		pkgFiles = append(pkgFiles, files[i])
		pkgPaths = append(pkgPaths, path)
	}

	return pkgFiles, pkgPaths, fset, suppressions, parseIssues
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

	var next atomic.Int64
	var wg sync.WaitGroup

	for range workers {
		wg.Go(func() {
			for {
				k := int(next.Add(1)) - 1
				if k >= n {
					return
				}

				fn(order[k])
			}
		})
	}

	wg.Wait()
}

func (l *Linter) parsePackageInputsStrict(inputs []packageInput) (
	[]*ast.File, []string, *token.FileSet, map[string][]rules.Suppression, error,
) {
	fset := token.NewFileSet()
	pkgFiles := make([]*ast.File, 0, len(inputs))
	pkgPaths := make([]string, 0, len(inputs))
	suppressions := make(map[string][]rules.Suppression, len(inputs))

	for _, input := range inputs {
		file, err := l.parseFile(fset, input.Path, input.Src)
		if err != nil {
			return nil, nil, nil, nil, exception.InternalError("applied fixes left %q invalid: %w", input.Path, err)
		}

		suppressions[input.Path] = rules.ProcessSuppressions(file.Comments, fset, file.Decls, file.Package)
		pkgFiles = append(pkgFiles, file)
		pkgPaths = append(pkgPaths, input.Path)
	}

	return pkgFiles, pkgPaths, fset, suppressions, nil
}

func (l *Linter) limitIssuesByTotal(issues []rules.Issue, totalIssues *int64) []rules.Issue {
	if l.MaxIssues <= 0 {
		return issues
	}

	return truncateIssues(issues, l.issueBudgetFromTotal(totalIssues))
}

func (l *Linter) issueBudgetFromTotal(totalIssues *int64) int {
	if l.MaxIssues <= 0 {
		return 0
	}

	remaining := l.MaxIssues - int(atomic.LoadInt64(totalIssues))
	if remaining <= 0 {
		return 0
	}

	return remaining
}

// walkPackages sends one job per directory under root that holds Go files, depth first,
// until enqueue returns false or done closes. A directory it cannot read is skipped.
func (l *Linter) walkPackages(root string, done <-chan struct{}, enqueue func(PackageJob) bool) {
	w := packageWalker{l: l, root: root, done: done, enqueue: enqueue}
	w.walk(root)
}

type packageWalker struct {
	l       *Linter
	root    string
	done    <-chan struct{}
	enqueue func(PackageJob) bool
}

func (w *packageWalker) stopped() bool {
	select {
	case <-w.done:
		return true
	default:
		return false
	}
}

// walk sends the job of dir, then walks its subdirectories. It returns false once the walk
// must stop.
func (w *packageWalker) walk(dir string) bool {
	if w.stopped() {
		return false
	}

	entries, err := os.ReadDir(dir)
	if err != nil || (dir != w.root && isNestedModule(entries)) {
		return true
	}

	job, dirs, ok := w.scan(dir, entries)
	if !ok || (len(job.files) > 0 && !w.enqueue(job)) {
		return false
	}

	for _, subdir := range dirs {
		if !w.walk(subdir) {
			return false
		}
	}

	return true
}

// scan splits the entries of dir into the job of its Go files and the subdirectories to walk.
// It reports false when the walk stopped meanwhile.
func (w *packageWalker) scan(dir string, entries []os.DirEntry) (PackageJob, []string, bool) {
	caching := w.l.Cache.enabledForRun()
	files := make([]string, 0, len(entries))
	inputs := make([]packageInput, 0, len(entries))
	dirs := make([]string, 0, len(entries))

	for _, entry := range entries {
		if w.stopped() {
			return PackageJob{}, nil, false
		}

		name := entry.Name()
		path := filepath.Join(dir, name)

		if entry.IsDir() {
			if !skipDir(name) {
				dirs = append(dirs, path)
			}

			continue
		}

		if !strings.HasSuffix(name, ".go") || ignoredByGo(name) {
			continue
		}

		input, ok := w.l.admitFile(path, entry, caching)
		if !ok {
			continue
		}

		if caching {
			inputs = append(inputs, input)
		}

		files = append(files, path)
	}

	if len(inputs) > 1 {
		sort.Slice(inputs, func(i, j int) bool {
			return inputs[i].NormalizedPath < inputs[j].NormalizedPath
		})
	}

	return PackageJob{dirPath: dir, files: files, inputs: inputs}, dirs, true
}

// admitFile reports whether a Go file is linted: not when it is over --max-file-size. With
// the cache on it also returns the file's stamps, which the cache compares.
func (l *Linter) admitFile(path string, entry os.DirEntry, caching bool) (packageInput, bool) {
	if caching {
		info, err := entry.Info()
		if err != nil || (l.MaxFileSize > 0 && info.Size() > l.MaxFileSize) {
			return packageInput{}, false
		}

		return packageProbeFromInfo(path, info), true
	}

	if l.MaxFileSize > 0 {
		info, err := entry.Info()
		if err == nil && info.Size() > l.MaxFileSize {
			return packageInput{}, false
		}
	}

	return packageInput{}, true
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

// stopAt is the stop check for a single-file run: nil without a limit.
func (l *Linter) stopAt() func(int) bool {
	if l.MaxIssues <= 0 {
		return nil
	}

	return func(current int) bool { return current >= l.MaxIssues }
}

// parseFile parses one file, reading it when src is nil. Comments only matter to
// suppressions and to the files a fix rewrites, since format.Node drops comments it was not
// given. A run that cannot write skips them in files without a suppression marker: a
// substring search is far cheaper than building every comment group. A generated file that
// is linted keeps its comments, which tell analyzeFile not to offer or apply fixes.
func (l *Linter) parseFile(fset *token.FileSet, path string, src []byte) (*ast.File, error) {
	if src == nil {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}

		src = data
	}

	mode := l.ParseMode
	if l.commentsOnDemand && !bytes.Contains(src, suppressionMarker) && !(l.lintGenerated && isGenerated(src)) {
		mode &^= parser.ParseComments
	}

	return parser.ParseFile(fset, path, src, mode)
}

var suppressionMarker = []byte(rules.SuppressionMarker)
