package sample

import (
	"math"
	"sync/atomic"
)

type local struct{}

func (local) AddInt64(p *int64, n int64) int64 { return *p + n }

func sum(total, other *int64, list []int64) int64 {
	atomic.AddInt64(total, 1)

	now := atomic.AddInt64(total, 1)
	*other = atomic.AddInt64(total, now)
	list[0] = atomic.AddInt64(&list[1], 1)
	*total = atomic.LoadInt64(total)

	var before int64
	before = atomic.SwapInt64(total, 0)
	*total = int64(math.Abs(float64(before)))

	return now
}

func shadowed(total int64) int64 {
	var atomic local

	total = atomic.AddInt64(&total, 1)

	return total
}
