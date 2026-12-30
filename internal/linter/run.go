package linter

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

const (
	// jobsPerWorker keeps the walker this many packages ahead of each worker.
	jobsPerWorker = 2
	// segmentsAhead is how many segments may wait for the ones before them.
	segmentsAhead = 1024
	// maxPendingIssues is how many rendered issues may wait for a slow package or a slow reader
	// before the walker stops handing out work. It bounds the memory of the output.
	maxPendingIssues = 16 << 10
	// issuesPerChunk makes a chunk about 200 KB of output: large writes, and buffers that fit a
	// core's cache.
	issuesPerChunk = 1024
	// issuesPerPart is how many issues of one file, or of a package that the cache had, are rendered at
	// once. The writer does it for longer lists, a part at a time: the output of a large table takes
	// five times the memory of its issues.
	issuesPerPart = 8 * issuesPerChunk
	// maxCachedWorkers is enough for packages the cache answers: reading and rendering issues is
	// bound by memory, and more workers only add CPU time.
	maxCachedWorkers = 6
	// maxFirstWorkers is enough for a run with a limit, which often ends after a few files: more take as
	// long, and much more CPU time. Another can join them for each filesPerWorker files linted, as the run
	// may go through all.
	maxFirstWorkers = 4
	filesPerWorker  = 32
)

// Renderer prepares the output of a few issues, sorted by path and position, and returns the
// function that writes it. Run creates one per goroutine, so it can keep scratch state, and
// calls the returned functions one at a time, in output order. It must not keep the issues or
// the sources, which spare it reading the files again. A file may be missing from them.
type Renderer func(issues []rules.Issue, sources Sources) (write func() error)

// Sources are the files of a package as they were linted, sorted by path.
type Sources []Source

type Source struct {
	Path string
	Data []byte
}

// Find returns the source of the file at path, or nil.
func (s Sources) Find(path string) *Source {
	i, ok := slices.BinarySearchFunc(s, path, func(src Source, path string) int { return strings.Compare(src.Path, path) })
	if !ok {
		return nil
	}

	return &s[i]
}

// run is what the walker, the workers and the writer of one Run share.
type run struct {
	l     *Linter
	jobs  chan *packageJob
	order chan segment
	// files offers a package to idle workers, which lint some of its files, and chunks offers them
	// a chunk of a package to render.
	files  chan *pkg
	chunks chan func(Renderer)
	first  *firstIssues
	// reads is set when the run checks nothing, so that a config with the linter off changes nothing.
	reads bool

	// linting has the workers. started counts them, up to workers, and linted the files that they are done with.
	linting     sync.WaitGroup
	started     atomic.Int64
	linted      atomic.Int64
	workers     int
	newRenderer func() Renderer

	// open is how many packages are not finished, plus one while the walker looks for more.
	open     atomic.Int64
	finished chan struct{} // closed when open drops to 0

	mu      sync.Mutex
	settled sync.Cond // signaled when pending drops or the run stops
	pending int       // issues rendered and not yet written
}

// packageJob is one package to lint, or a file linted alone.
type packageJob struct {
	path  string
	files []string // sorted
	place
	// starts has the index in files where each segment starts: the files between two
	// subdirectories stay together, as the output has the subdirectory's files in between.
	starts []int
	// entries are what the folder has, nil when the job is about a file.
	entries []os.DirEntry
	done    chan struct{}
	// chunks are those of each file, set before done closes, and issues is how many they have. The
	// first file of a segment can have the ones of all of it. Nil when there is nothing to write.
	chunks [][]chunk
	issues int
	// sources has each file that Linter.FilesWith found, set before done closes.
	sources Sources
}

// segment is a stretch of a package's files that no file of another package comes between, or a folder that
// cannot be checked.
type segment struct {
	job   *packageJob
	index int
	bad   *badFolder
}

type chunk struct {
	write func() error
	// issues are what it writes, which are only valid without write: then they are a list for the writer to
	// render, and sources has their files.
	issues  []rules.Issue
	sources Sources
}

// Run lints targets and writes their issues in output order, by path and then by position,
// each file as soon as it and all the files before it are done. targets are absolute paths in
// that order, none inside another. The error is the first one a write returned or, once all is written, that of the
// folders that it left out, whose exception.Problems say why.
func (l *Linter) Run(targets []string, newRenderer func() Renderer) error {
	folders, err := foldersOf(targets)
	if err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	l.suppressed.Store(0)
	l.passes.Store(0)
	l.changed.Store(0)
	l.off = false
	l.linted.Store(false)

	workers := max(l.Workers, 1)
	r := l.newRun(workers, l.MaxIssues)

	r.newRenderer = newRenderer
	r.startWorkers(l.isCached(folders))

	go r.sendTargets(targets, folders)

	out := writer{run: r, render: newRenderer(), left: l.MaxIssues}
	err = out.writeAll()
	r.linting.Wait()

	for _, p := range l.projects {
		_ = p.cache.close() // the next run is slower without the cache, and nothing else
	}

	return cmp.Or(err, unchecked(out.bad))
}

func (l *Linter) newRun(workers, limit int) *run {
	r := &run{
		l:      l,
		jobs:   make(chan *packageJob, workers*jobsPerWorker),
		order:  make(chan segment, segmentsAhead),
		files:  make(chan *pkg),
		chunks: make(chan func(Renderer)),
		first:  newFirstIssues(limit),

		workers:  workers,
		finished: make(chan struct{}),
	}
	r.open.Store(1)
	r.settled.L = &r.mu

	return r
}

// foldersOf returns the folder of each target, which is the target itself unless it is a file.
func foldersOf(targets []string) ([]string, error) {
	folders := make([]string, len(targets))

	for i, target := range targets {
		info, err := os.Stat(target)
		if err != nil {
			return nil, exception.CommandError("could not access %q: %w", target, errors.Unwrap(err))
		}

		if folders[i] = target; !info.IsDir() {
			folders[i] = filepath.Dir(target)
		}
	}

	return folders, nil
}

// isCached reports whether the cache has packages for the config of the first folder, which most of the others
// share. Without work nothing needs the cache, and a large one takes milliseconds to read.
func (l *Linter) isCached(folders []string) bool {
	if len(folders) == 0 || !l.changes.Any() {
		return false
	}

	here, bad := l.placeOf(folders[0])

	return bad == nil && here.cache.ready()
}

// sendTargets sends the packages of the targets in output order, and closes the channels.
func (r *run) sendTargets(targets, folders []string) {
	defer close(r.order)
	defer close(r.jobs)
	defer r.finishOne()

	for i, target := range targets {
		if !r.l.changes.Below(folders[i]) {
			continue
		}

		here, bad := r.l.placeOf(folders[i])

		switch {
		case bad != nil:
			r.order <- segment{bad: bad}
		case folders[i] == target:
			r.walk(target, here, true)
		case !r.first.excludes(target) && r.l.changes.In(folders[i]):
			job := newPackageJob(target, []string{target})
			job.place = here
			r.send(job, 0)
		}
	}
}

// startWorkers starts the first workers. Each package linted adds another, and so does each file that finds the
// others busy.
//
// With a limit it starts one, few join it at first, and none does once the limit is reached: a limit often
// falls in the first packages, and what other workers would have started by then is wasted CPU. With a filled
// cache it starts maxCachedWorkers, and only packages that changed add more. The workers can double with
// every round, so a run that needs all of them soon has them.
func (r *run) startWorkers(isCached bool) {
	initial := r.workers

	switch {
	case r.l.MaxIssues > 0:
		initial = 1
	case isCached:
		initial = min(r.workers, maxCachedWorkers)
	}

	for range initial {
		r.addWorker(r.workers, nil)
	}
}

// addWorker starts another worker, which first helps with p unless it is nil. It does not when there are as
// many as most, or when the limit is reached.
func (r *run) addWorker(most int, p *pkg) {
	if r.l.MaxIssues > 0 {
		most = min(most, maxFirstWorkers+int(r.linted.Load())/filesPerWorker)
	}

	if n := r.started.Load(); n < int64(most) && !r.first.reached() && r.started.CompareAndSwap(n, n+1) {
		r.linting.Go(func() { r.work(p) })
	}
}

func (r *run) work(p *pkg) {
	w := worker{run: r, render: r.newRenderer()}

	if p != nil {
		w.lintFiles(p)
	}

	for job := w.next(); job != nil; job = w.next() {
		most := r.workers
		if cached := w.lint(job); cached {
			most = min(most, maxCachedWorkers)
		}

		r.addWorker(most, nil)
	}
}

type worker struct {
	run    *run
	render Renderer
	cached cachedPackage
}

// next returns the next package, or nil after the last one. While there is none, it helps with
// those of other workers.
func (w *worker) next() *packageJob {
	jobs := w.run.jobs

	for {
		select {
		case job, ok := <-jobs:
			if ok {
				return job
			}

			jobs = nil // there are no more
		case p := <-w.run.files:
			w.lintFiles(p)
		case renderChunk := <-w.run.chunks:
			renderChunk(w.render)
		case <-w.run.finished:
			return nil
		}
	}
}

// finishOne counts a package that is done.
func (r *run) finishOne() {
	if r.open.Add(-1) == 0 {
		close(r.finished)
	}
}

// lint lints one package, or its first files when others help, and renders its issues. It
// reports whether the cache had them.
func (w *worker) lint(job *packageJob) (cached bool) {
	r, l := w.run, w.run.l

	files, skips := job.files, job.skips
	if i := slices.IndexFunc(files, skips); i >= 0 {
		files = slices.Clone(files)
		files = append(files[:i], slices.DeleteFunc(files[i+1:], skips)...)
	}

	// Files come in path order: when the first one is excluded, so is the package.
	if len(files) == 0 || r.first.excludes(files[0]) {
		w.end(job)
		return false
	}

	if !l.linted.Load() {
		l.linted.Store(true)
	}

	first := r.first

	if l.changes != nil {
		first = nil // it is about the issues to show, which finish knows

		for _, path := range files {
			if l.changes.Has(path) {
				l.changed.Add(1)
			}
		}
	}

	p := l.openPackage(job, files, first, &w.cached)
	if p == nil {
		w.renderAll(job, w.cached.issues, nil)
		l.suppressed.Add(int64(suppressedIn(w.cached.inputs)))
		w.end(job)

		if l.MaxIssues > 0 || job.issues > issuesPerPart {
			w.cached.issues = nil // the chunks keep them
		}

		return true
	}

	job.chunks = make([][]chunk, len(job.files))

	if p.known {
		w.finish(p)
	} else {
		w.lintFiles(p)
	}

	return false
}

// lintFiles lints files of p until none is left to start, and renders the issues of each while the
// core has the file at hand. The worker that ends the last one finishes the package.
func (w *worker) lintFiles(p *pkg) {
	for {
		i := int(p.next.Add(1)) - 1
		if i >= len(p.files) {
			return
		}

		if i+1 < len(p.files) {
			select {
			case w.run.files <- p:
			default: // every worker is busy
				w.run.addWorker(w.run.workers, p)
			}
		}

		w.run.l.lintFile(p, i)
		w.run.linted.Add(1)

		if f := p.files[i]; len(f.waiting) == 0 && !w.run.l.needsWhole() {
			w.renderFile(p.job, f)
		}

		if p.left.Add(-1) == 0 {
			w.finish(p)
		}
	}
}

func (w *worker) finish(p *pkg) {
	l := w.run.l

	var unfixed interface{ Unwrap() []error } // what errors.Join returns
	if errors.As(l.closePackage(p), &unfixed) {
		for _, err := range unfixed.Unwrap() {
			render.Warnf("%s", exception.Message(err))
		}
	}

	if l.needsWhole() {
		issues := p.fixedAndLeft()
		w.run.first.addAll(issues)
		w.renderAll(p.job, issues, l.sources(p))
	} else {
		for _, f := range p.files {
			p.job.issues += len(f.issues)

			if len(f.waiting) > 0 {
				w.renderFile(p.job, f)
			}
		}
	}

	l.suppressed.Add(int64(p.suppressed()))
	w.end(p.job)
	w.free(p)
}

// free gives back the memory of the files of p, which is done. The writer needs the ones of long lists, and
// all of them at the limit of a run, and the texts that git has are the ones of the changes.
func (w *worker) free(p *pkg) {
	if l := w.run.l; l.changes != nil || l.MaxIssues > 0 && p.job.issues > 0 {
		return
	}

	for _, f := range p.files {
		if len(f.issues) <= issuesPerPart {
			readfile.Free(f.src)
		}
	}
}

// needsWhole reports whether only a whole package tells which issues to show: fixes change them, and
// the old ones of a run about changes come out.
func (l *Linter) needsWhole() bool { return l.Write || l.changes != nil }

// end marks a job as done.
func (w *worker) end(job *packageJob) {
	w.run.addPending(job.issues)
	close(job.done)
	w.run.finishOne()
}

// renderFile renders the issues of one file of a job.
func (w *worker) renderFile(job *packageJob, f *file) {
	if len(f.issues) > 0 {
		job.chunks[f.index] = w.run.renderList(w.render, f.issues, Sources{{Path: f.path, Data: f.src}})
	}
}

// sources returns the files of p that were read, unless fixes changed them.
func (l *Linter) sources(p *pkg) (sources Sources) {
	for _, f := range p.files {
		if f.src != nil && !l.Write {
			sources = append(sources, Source{Path: f.path, Data: f.src})
		}
	}

	return sources
}

// renderAll renders the issues of all the files of a job.
func (w *worker) renderAll(job *packageJob, issues []rules.Issue, sources Sources) {
	if len(issues) == 0 {
		return
	}

	job.issues = len(issues)

	if job.chunks == nil {
		job.chunks = make([][]chunk, len(job.files))
	}

	for i, start := range job.starts {
		end := len(issues)
		if i+1 < len(job.starts) {
			end, _ = slices.BinarySearchFunc(issues, job.files[job.starts[i+1]], func(issue rules.Issue, path string) int {
				return strings.Compare(issue.Path, path)
			})
		}

		job.chunks[start] = w.run.renderList(w.render, issues[:end], sources)
		issues = issues[end:]
	}
}

// renderList renders issues in chunks. It leaves them to the writer when they are too many, and when there is a limit:
// most would never be written.
func (r *run) renderList(renderer Renderer, issues []rules.Issue, sources Sources) []chunk {
	if r.l.MaxIssues > 0 || len(issues) > issuesPerPart {
		return []chunk{{issues: issues, sources: sources}}
	}

	return r.renderChunks(renderer, issues, sources)
}

// renderChunks renders issues in chunks, some on idle workers when there are many.
func (r *run) renderChunks(renderer Renderer, issues []rules.Issue, sources Sources) []chunk {
	var rendering sync.WaitGroup
	defer rendering.Wait()

	chunks := make([]chunk, (len(issues)+issuesPerChunk-1)/issuesPerChunk)

	for i := range chunks {
		c := &chunks[i]
		c.issues = issues[i*issuesPerChunk : min((i+1)*issuesPerChunk, len(issues))]

		if i+1 == len(chunks) {
			c.write = renderer(c.issues, sources)
			break
		}

		rendering.Add(1)

		renderChunk := func(renderer Renderer) {
			defer rendering.Done()
			c.write = renderer(c.issues, sources)
		}

		select {
		case r.chunks <- renderChunk:
		default:
			renderChunk(renderer)
		}
	}

	return chunks
}

// writer writes the segments in output order until the limit, an error or the end.
type writer struct {
	run    *run
	render Renderer
	left   int          // issues the limit still lets through
	bad    []*badFolder // of the folders that nothing was checked in
}

func (w *writer) writeAll() error {
	r := w.run

	// Writing can end the process, when the reader closes a pipe. A run that fixes files
	// finishes them all first.
	var held []segment
	if r.l.Write {
		for s := range r.order {
			held = append(held, s)
		}

		r.linting.Wait()
	}

	var err error

	write := func(s segment) {
		if err != nil || r.first.stopped() {
			return
		}

		if err = w.write(s); err != nil {
			r.stop()
		}
	}

	for _, s := range held {
		write(s)
	}

	for s := range r.order {
		write(s)
	}

	return err // @serenity-ignore no-unwrapped-errors: the caller's own error, passed back
}

// write writes one segment when its package is done.
func (w *writer) write(s segment) error {
	if s.bad != nil {
		w.bad = append(w.bad, s.bad)
		return nil
	}

	<-s.job.done

	if s.index == 0 {
		w.run.addPending(-s.job.issues)
	}

	if s.job.chunks == nil {
		return nil
	}

	end := len(s.job.files)
	if s.index+1 < len(s.job.starts) {
		end = s.job.starts[s.index+1]
	}

	for i := s.job.starts[s.index]; i < end; i++ {
		if done, err := w.writeChunks(s.job.chunks[i]); done || err != nil {
			return err // @serenity-ignore no-unwrapped-errors: the caller's own error, passed back
		}

		s.job.chunks[i] = nil
	}

	return nil
}

// writeChunks writes chunks, or what the limit leaves of them. done is set at the limit.
func (w *writer) writeChunks(chunks []chunk) (done bool, err error) {
	for _, c := range chunks {
		if c.write != nil {
			done, err = w.writeChunk(c)
		} else {
			done, err = w.writeList(c)
		}

		if done || err != nil {
			break
		}
	}

	return done, err
}

// writeList renders and writes the issues of c, or what the limit leaves of them, a part at a time.
func (w *writer) writeList(c chunk) (done bool, err error) {
	if w.run.l.MaxIssues > 0 {
		c.issues = c.issues[:min(len(c.issues), w.left)]
	}

	for part := range slices.Chunk(c.issues, issuesPerPart) {
		if done, err = w.writeChunks(w.run.renderChunks(w.render, part, c.sources)); done || err != nil {
			break
		}
	}

	return done, err
}

// writeChunk writes a chunk. done is set at the limit.
func (w *writer) writeChunk(c chunk) (done bool, err error) {
	if err := c.write(); err != nil {
		return false, err
	}

	if w.left -= len(c.issues); w.left != 0 {
		return false, nil // without a limit it is below zero
	}

	w.run.stop()

	return true, nil
}

func (r *run) stop() {
	r.first.stop()
	r.addPending(0)
}

func (r *run) addPending(issues int) {
	r.mu.Lock()
	r.pending += issues
	r.mu.Unlock()
	r.settled.Broadcast()
}

// send queues a segment in output order, and its package for the workers with the first one, unless the config
// turns the linter off.
func (r *run) send(job *packageJob, index int) {
	if bool(job.config.Linter.Off) && !r.reads {
		r.l.off = true
		return
	}

	if index == 0 {
		// The writer never waits for a package that is not handed out, so pending always drops.
		r.mu.Lock()
		for r.pending > maxPendingIssues && !r.l.Write && !r.first.stopped() {
			r.settled.Wait()
		}
		r.mu.Unlock()

		r.open.Add(1)
		r.jobs <- job
	}

	r.order <- segment{job: job, index: index}
}

func newPackageJob(path string, files []string) *packageJob {
	return &packageJob{path: path, files: files, starts: []int{0}, done: make(chan struct{})}
}

// walk sends the packages under dir in output order, other modules too. It skips a directory that the issue
// limit, files.exclude or a run about changes rules out. A target is a folder whose own config here has already.
func (r *run) walk(dir string, here place, target bool) {
	if r.first.excludesDir(dir) || here.exclude.Cover() || !r.l.changes.Below(dir) {
		return
	}

	entries, err := r.l.changes.ReadDir(dir)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return // something removed it since its parent was read
	case err != nil:
		r.order <- segment{bad: unreadableFolder(dir, err)}
		return
	}

	job, items, configs := scan(dir, entries)

	// What is staged is only Go code: a config counts as the disk has it.
	if !target && r.l.configs != nil && (configs != nil || r.l.changes != nil && r.l.changes.Staged) {
		file, err := config.Among(dir, configs)

		var bad *badFolder
		if here, bad = r.l.withConfig(dir, here, file, err); bad != nil {
			r.order <- segment{bad: bad}
			return
		}
	}

	if job != nil {
		job.place = here
	}

	for _, item := range items {
		if item.subdir != "" {
			r.walk(item.subdir, here.below(item.subdir), false)
		} else if r.l.changes.In(dir) {
			r.send(job, item.segment)
		}
	}
}

// dirItem is a subdirectory to walk or a segment of the directory's own files.
type dirItem struct {
	subdir  string
	segment int
}

// HasText reports whether what has a mode is a file with a text. A named pipe would keep a run waiting for one, and
// that of some devices has no end.
func HasText(mode fs.FileMode) bool {
	return mode&(fs.ModeDir|fs.ModeNamedPipe|fs.ModeSocket|fs.ModeDevice|fs.ModeCharDevice) == 0
}

// isText is HasText for an entry of dir, and for what it links to. A link to nothing stays, as an error that says so.
func isText(dir string, entry fs.DirEntry) bool {
	mode := entry.Type()

	if mode&fs.ModeSymlink != 0 {
		if info, err := os.Stat(filepath.Join(dir, entry.Name())); err == nil {
			mode = info.Mode()
		}
	}

	return HasText(mode)
}

// scan splits the entries of dir into the job of its Go files, nil without any, and what to send, in output order.
// configs are those that have a name as that of a config.
func scan(dir string, entries []os.DirEntry) (job *packageJob, items []dirItem, configs []os.DirEntry) {
	// Paths order a directory as if its name ended in a separator: a-b/x.go, a.go, a/x.go.
	inOrder := slices.IsSortedFunc(entries, compareEntries)
	if !inOrder {
		slices.SortFunc(entries, compareEntries)
	}

	inside := strings.TrimSuffix(dir, string(os.PathSeparator)) + string(os.PathSeparator)
	inSegment := false

	for i, entry := range entries {
		name := entry.Name()

		switch {
		case entry.IsDir():
			if !skipDir(name) {
				items = append(items, dirItem{subdir: inside + name})
				inSegment = false
			}
		case strings.HasSuffix(name, ".go") && !ignoredByGo(name) && isText(dir, entry):
			if job == nil {
				job = newPackageJob(dir, make([]string, 0, len(entries)-i))
				job.starts, job.entries = job.starts[:0], entries
			}

			if !inSegment {
				items = append(items, dirItem{segment: len(job.starts)})
				job.starts = append(job.starts, len(job.files))
				inSegment = true
			}

			job.files = append(job.files, inside+name)
		case config.MayBeNamed(name):
			configs = append(configs, entry)
		}
	}

	return job, items, configs
}

func compareEntries(a, b os.DirEntry) int {
	x, y := a.Name(), b.Name()
	n := min(len(x), len(y))

	if c := strings.Compare(x[:n], y[:n]); c != 0 {
		return c
	}

	return cmp.Compare(byteAfter(a, n), byteAfter(b, n))
}

// byteAfter returns the byte at n in the path of a file below entry, or -1 past its end.
func byteAfter(entry os.DirEntry, n int) int {
	switch name := entry.Name(); {
	case n < len(name):
		return int(name[n])
	case entry.IsDir():
		return os.PathSeparator
	default:
		return -1
	}
}

// GoFiles returns the Go files below dir, those of other modules too, but the ones that no run reads.
func GoFiles(dir string) (files []string) {
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil || path == dir:
			return nil // what cannot be read has no files to check
		case entry.IsDir():
			if skipDir(entry.Name()) {
				return filepath.SkipDir
			}
		case strings.HasSuffix(path, ".go") && !ignoredByGo(entry.Name()):
			files = append(files, path)
		}

		return nil
	})

	return files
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
