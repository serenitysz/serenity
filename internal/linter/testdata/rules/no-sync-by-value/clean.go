package sample

import (
	"sync"
	"sync/atomic"
)

type safe struct {
	mu   *sync.Mutex
	list []cache
	byID map[string]cache
	one  sync.Locker
}

func add(wg *sync.WaitGroup, hits *atomic.Int64, s safe) {
	hits.Add(int64(len(s.list)))
	wg.Done()
}

func (c *cache) set(key string, n int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.items[key] = n
}

func (s safe) lock(list []sync.Mutex, ch chan sync.Mutex, fn func(sync.Mutex)) {
	s.mu.Lock()
}

func generic[T any](v T, list ...sync.Mutex) sync.Mutex {
	return sync.Mutex{}
}

type node struct {
	next *node
	list [2]*node
}

func (n node) last() bool { return n.next == nil }

// In what follows, cache is another type than the one of the package.

func parameter[cache any](c cache) cache { return c }

type box[cache any] struct{ value cache }

func (b box[cache]) get(c cache) cache { return c }

func (b *box[cache]) list(more ...cache) [2]box[cache] { return [2]box[cache]{*b, {more[0]}} }

func local() int {
	type cache struct{ n int }

	size := func(c cache, list [2]cache) int { return c.n + len(list) }

	return size(cache{1}, [2]cache{})
}
