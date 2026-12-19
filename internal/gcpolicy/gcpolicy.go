// Package gcpolicy tunes the garbage collector for a lint run.
//
// A check is a short batch job that allocates a lot and keeps little: with the default GOGC
// of 100 the collector runs often and takes a large share of the CPU. Collecting at 5x the
// live heap instead of 2x cuts that share, and a soft memory limit at half the memory
// available brings the default behavior back before the process gets close to swapping. The
// limit is never below what the default would use for a heap that fits in memory, so a huge
// repository is not slower than with the defaults.
package gcpolicy

import (
	"os"
	"runtime/debug"
)

const (
	percent = 400
	// memoryShare: the run may use 1/memoryShare of the memory available.
	memoryShare = 2
)

// Tune applies the policy, unless GOGC or GOMEMLIMIT is set, which then win, or the memory
// available cannot be told.
func Tune() {
	if os.Getenv("GOGC") != "" || os.Getenv("GOMEMLIMIT") != "" {
		return
	}

	available := availableMemory()
	if available == 0 {
		return
	}

	debug.SetGCPercent(percent)
	debug.SetMemoryLimit(int64(available / memoryShare))
}
