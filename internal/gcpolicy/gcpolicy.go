// Package gcpolicy tunes the garbage collector for a lint run.
//
// A run is a short batch job that allocates a lot and keeps little: a few files for each worker.
// The default, to collect each time the heap has twice what the last collection left alive, is made
// for programs that share the machine for days. Here it would collect every few megabytes, and take a
// large share of the CPU to free memory that nobody waits for.
//
// So a run may always use some memory, more with more threads: most runs end before that and never
// collect, and the others collect again only when they are back there. Above it, the heap grows to
// three times what is alive. More would take memory and save little time, as a small heap is cheap
// to collect. A soft limit at half the memory available makes collections as frequent as they need to
// be before the process gets close to swapping. The limit is never below what the default would use for
// a heap that fits in memory, so a huge repository is not slower than with the defaults.
package gcpolicy

import (
	"math"
	"os"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
)

const (
	// percent makes the heap grow to three times what is alive.
	percent = 200
	// defaultPercent is for systems that do not tell the memory available.
	defaultPercent = 100
	// memoryShare: the run may use 1/memoryShare of the memory available.
	memoryShare = 2

	// A run may always use ownMemory and threadMemory for each thread, up to mostMemory. Runs of 1 to 16
	// threads over the standard library are fastest around it: with less they collect too often, and with
	// more they touch more new memory, which takes time too.
	ownMemory    = 32 << 20
	threadMemory = 8 << 20
	mostMemory   = 128 << 20
	// runtimeShare: of that memory, 1/runtimeShare is for the stacks and the runtime, not for the heap.
	runtimeShare = 4

	hundred = 100
)

// Tune applies the policy, unless GOGC or GOMEMLIMIT is set, which then win.
func Tune() {
	if os.Getenv("GOGC") != "" || os.Getenv("GOMEMLIMIT") != "" {
		return
	}

	growth, limit := percent, int64(availableMemory()/memoryShare)
	if limit == 0 {
		growth, limit = defaultPercent, math.MaxInt64
	}

	memory := min(ownMemory+threadMemory*int64(runtime.GOMAXPROCS(0)), mostMemory)
	heap := uint64(memory - memory/runtimeShare)

	// Without a percentage the limit alone starts the first collection.
	debug.SetGCPercent(-1)
	debug.SetMemoryLimit(min(memory, limit))

	live := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}

	afterCollections(func() {
		metrics.Read(live)
		debug.SetGCPercent(max(growth, percentTo(heap, live[0].Value.Uint64())))
		debug.SetMemoryLimit(limit)
	})
}

// percentTo returns the percentage that makes the next collection start when a heap with live bytes alive
// has size bytes.
func percentTo(size, live uint64) int {
	return int(hundred*size/max(live, 1)) - hundred
}

// afterCollections calls f after each collection, in the goroutine that runs the finalizers.
func afterCollections(f func()) {
	runtime.SetFinalizer(new(*int), func(**int) {
		f()
		afterCollections(f)
	})
}
