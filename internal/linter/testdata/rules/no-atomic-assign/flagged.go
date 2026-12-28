package sample

import (
	"sync/atomic"
	other "sync/atomic"
)

type counter struct {
	total int64
	flags uint32
}

func (c *counter) hit(list []uint64, p *int32, next func() int) {
	c.total = atomic.AddInt64(&c.total, 1) // want `atomic.AddInt64 changes c.total already; the assignment is not atomic, and can undo what another goroutine does`
	list[0] = other.AddUint64(&list[0], 1) // want `atomic.AddUint64 changes list[0] already; the assignment is not atomic, and can undo what another goroutine does`
	*p = atomic.AddInt32(p, 1)             // want `atomic.AddInt32 changes *p already; the assignment is not atomic, and can undo what another goroutine does`

	// The value from before: without the assignment, the code says something else.
	c.flags = atomic.OrUint32(&c.flags, 1)   // want `atomic.OrUint32 changes c.flags already; the assignment is not atomic, and can undo what another goroutine does`
	c.flags = atomic.AndUint32(&c.flags, 1)  // want `atomic.AndUint32 changes c.flags already; the assignment is not atomic, and can undo what another goroutine does`
	c.flags = atomic.SwapUint32(&c.flags, 1) // want `atomic.SwapUint32 changes c.flags already; the assignment is not atomic, and can undo what another goroutine does`

	// The function runs twice.
	list[next()] = atomic.AddUint64(&list[next()], 1) // want `atomic.AddUint64 changes list[next()] already; the assignment is not atomic, and can undo what another goroutine does`

	total := int64(0)
	total, *p = atomic.AddInt64(&total, 1), atomic.AddInt32(p, 1) // want `atomic.AddInt64 changes total already; the assignment is not atomic, and can undo what another goroutine does` `atomic.AddInt32 changes *p already; the assignment is not atomic, and can undo what another goroutine does`
	c.total = total
}
