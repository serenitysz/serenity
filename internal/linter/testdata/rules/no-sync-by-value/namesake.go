package sample

import (
	"example.com/sync"

	"example.com/atomic"
	gosync "sync"
)

type namesake struct {
	pool sync.Pool
	hits atomic.Value
}

func other(pool sync.Pool, hits atomic.Value, n namesake) {}

func renamed(mu gosync.Mutex) { // want `a call copies the gosync.Mutex in "mu"; use a pointer`
	mu.Lock()
}
