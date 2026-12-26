package linter

import (
	"container/heap"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/serenitysz/serenity/internal/rules"
)

// firstIssues finds which files can still reach the output of a run with a limit, which holds
// the first max issues by path and then by position. Workers add files in whatever order they
// finish them.
//
// It holds the smallest paths whose issues add up to max. The largest of them is the bound:
// no file past it can reach the output, so the workers and the walker skip those files. The
// bound only ever moves down, which makes a stale read safe: it costs work, not correctness.
//
// Without a limit (max 0) it excludes nothing until the run stops. A nil one excludes nothing.
type firstIssues struct {
	bound atomic.Pointer[string]
	max   int

	mu    sync.Mutex
	files fileHeap
	total int
}

// fileCount is how many issues a file has.
type fileCount struct {
	path   string
	issues int
}

func newFirstIssues(limit int) *firstIssues {
	return &firstIssues{max: limit}
}

// stopped is the bound of a run whose output is complete: every path sorts after it.
var stopped = new(string)

func (f *firstIssues) stop() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.bound.Store(stopped)
}

func (f *firstIssues) stopped() bool {
	return f.bound.Load() == stopped
}

// reached reports whether the files added so far hold max issues.
func (f *firstIssues) reached() bool {
	return f.bound.Load() != nil
}

// excludes reports whether path sorts after every file that can still reach the output.
func (f *firstIssues) excludes(path string) bool {
	if f == nil {
		return false
	}

	bound := f.bound.Load()

	return bound != nil && path > *bound
}

// excludesDir reports whether every file under dir is excluded.
func (f *firstIssues) excludesDir(dir string) bool {
	return f.reached() && f.excludes(strings.TrimSuffix(dir, string(os.PathSeparator))+string(os.PathSeparator))
}

// add counts all the issues of one file. Each file is added once.
func (f *firstIssues) add(path string, issues int) {
	if f == nil || f.max == 0 || issues == 0 || f.excludes(path) {
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	heap.Push(&f.files, fileCount{path: path, issues: issues})
	f.total += issues

	for f.total-f.files[0].issues >= f.max {
		f.total -= f.files[0].issues
		heap.Pop(&f.files)
	}

	if f.total >= f.max && !f.stopped() {
		bound := f.files[0].path
		f.bound.Store(&bound)
	}
}

// addAll counts the issues of several files, each file's together.
func (f *firstIssues) addAll(issues []rules.Issue) {
	if f == nil || f.max == 0 {
		return
	}

	for start := 0; start < len(issues); {
		end := start + 1
		for end < len(issues) && issues[end].Path == issues[start].Path {
			end++
		}

		f.add(issues[start].Path, end-start)
		start = end
	}
}

// fileHeap is a max-heap by path.
type fileHeap []fileCount

func (h fileHeap) Len() int           { return len(h) }
func (h fileHeap) Less(i, j int) bool { return h[i].path > h[j].path }
func (h fileHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *fileHeap) Push(x any)        { *h = append(*h, x.(fileCount)) }

func (h *fileHeap) Pop() any {
	old := *h
	last := old[len(old)-1]
	*h = old[:len(old)-1]

	return last
}
