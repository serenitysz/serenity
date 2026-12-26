package linter

import (
	"container/heap"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/serenitysz/serenity/internal/rules"
)

// firstIssues keeps the first max issues of a run in output order: by path, then by
// position. Workers add files in whatever order they finish them, and the result depends
// only on the code, never on their number or timing.
//
// It holds the smallest paths whose issues add up to max. The largest of them is the bound:
// no file past it can reach the output, so the workers and the walker skip those files. The
// bound only ever moves down, which makes a stale read safe: it costs work, not correctness.
//
// A nil *firstIssues is a run without a limit: it excludes nothing.
type firstIssues struct {
	bound atomic.Pointer[string]
	max   int

	mu    sync.Mutex
	files fileHeap
	total int
}

// fileIssues are all the issues of one file, sorted by position.
type fileIssues struct {
	path   string
	issues []rules.Issue
}

func newFirstIssues(limit int) *firstIssues {
	return &firstIssues{max: limit}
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
	if f == nil || f.bound.Load() == nil {
		return false
	}

	return f.excludes(strings.TrimSuffix(dir, string(os.PathSeparator)) + string(os.PathSeparator))
}

// add offers all the issues of one file, sorted by position. Each file is added once.
func (f *firstIssues) add(path string, issues []rules.Issue) {
	if len(issues) == 0 || f.excludes(path) {
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	heap.Push(&f.files, fileIssues{path: path, issues: issues})
	f.total += len(issues)

	for f.total-len(f.files[0].issues) >= f.max {
		f.total -= len(f.files[0].issues)
		heap.Pop(&f.files)
	}

	if f.total >= f.max {
		bound := f.files[0].path
		f.bound.Store(&bound)
	}
}

// addRuns offers the issues of several files, each file's together and sorted by position.
func (f *firstIssues) addRuns(issues []rules.Issue) {
	for start := 0; start < len(issues); {
		end := start + 1
		for end < len(issues) && issues[end].Path == issues[start].Path {
			end++
		}

		f.add(issues[start].Path, issues[start:end:end])
		start = end
	}
}

// take returns the first issues in output order, once every file has been added.
func (f *firstIssues) take() []rules.Issue {
	slices.SortFunc(f.files, func(a, b fileIssues) int { return strings.Compare(a.path, b.path) })

	out := make([]rules.Issue, 0, min(f.total, f.max))
	for _, file := range f.files {
		out = append(out, file.issues[:min(len(file.issues), f.max-len(out))]...)
	}

	return out
}

// fileHeap is a max-heap by path.
type fileHeap []fileIssues

func (h fileHeap) Len() int           { return len(h) }
func (h fileHeap) Less(i, j int) bool { return h[i].path > h[j].path }
func (h fileHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *fileHeap) Push(x any)        { *h = append(*h, x.(fileIssues)) }

func (h *fileHeap) Pop() any {
	old := *h
	last := old[len(old)-1]
	old[len(old)-1] = fileIssues{}
	*h = old[:len(old)-1]

	return last
}
