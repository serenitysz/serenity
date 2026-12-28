package sample

import (
	"io"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
)

type collector struct{}

func (collector) GC() {}

func others(runtime collector) {
	runtime.GC()
}

func settings() {
	debug.SetGCPercent(50)
	runtime.Gosched()
}

// What measures the memory needs a collection before it.
func profile(w io.Writer) error {
	runtime.GC()

	return pprof.WriteHeapProfile(w)
}

func allocations(w io.Writer) func() error {
	return func() error {
		for range 2 {
			runtime.GC()
		}

		return pprof.Lookup("allocs").WriteTo(w, 0)
	}
}

func inUse() uint64 {
	var stats runtime.MemStats

	runtime.GC()
	runtime.ReadMemStats(&stats)

	return stats.HeapInuse
}
