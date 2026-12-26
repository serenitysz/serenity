// Package parallel splits loops over goroutines.
package parallel

import (
	"sync"
	"sync/atomic"
)

// For calls fn for 0..n-1 on up to workers goroutines, the caller's included. Each takes the
// next index when it is free.
func For(workers, n int, fn func(int)) {
	var next atomic.Int64

	work := func() {
		for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
			fn(i)
		}
	}

	var wg sync.WaitGroup
	for range min(workers, n) - 1 {
		wg.Go(work)
	}

	work()
	wg.Wait()
}
