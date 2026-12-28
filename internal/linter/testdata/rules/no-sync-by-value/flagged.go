package sample

import (
	"sync"
	"sync/atomic"
)

type cache struct {
	mu    sync.RWMutex
	items map[string]int
}

type outer struct {
	inner cache
}

type pair [2]outer

func work(wg sync.WaitGroup, job func()) { // want `a call copies the sync.WaitGroup in "wg"; use a pointer`
	defer wg.Done()

	job()
}

func (c cache) size() int { // want `a call copies the sync.RWMutex in "c"; use a pointer`
	return len(c.items)
}

func (o outer) size() int { // want `a call copies the sync.RWMutex in "o"; use a pointer`
	return o.inner.size()
}

func all(p pair, more ...*cache) int { // want `a call copies the sync.RWMutex in "p"; use a pointer`
	return len(p) + len(more)
}

func shared(hits atomic.Int64, pool sync.Pool) { // want `a call copies the atomic.Int64 in "hits"; use a pointer` `a call copies the sync.Pool in "pool"; use a pointer`
	pool.Put(hits.Load())
}

func pointer(atomic.Pointer[cache], elsewhere) { // want `a call copies the atomic.Pointer; use a pointer` `a call copies the sync.Cond; use a pointer`
}

var run = func(once sync.Once) { // want `a call copies the sync.Once in "once"; use a pointer`
	once.Do(func() {})
}

func embedded(s struct{ sync.Mutex }) { // want `a call copies the sync.Mutex in "s"; use a pointer`
	s.Lock()
}
