package sample

import "sync"

func (c *counter) set(n int) { c.total = n }

// The copy is what these work with.
func (c counter) with(n int) counter {
	c.total = n

	return c
}

func (c counter) double() int {
	c.total *= 2

	return c.total
}

func (c counter) sum(list []int) int {
	for range list {
		println(c.total)
		c.total++
	}

	return 0
}

func (c counter) later() func() int {
	get := func() int { return c.total }
	c.total++

	return get
}

func (c counter) address() *int {
	p := &c.total
	c.total = 1

	return p
}

// What is behind a pointer, a slice or a map is not a copy.
func (c counter) rename(name string) {
	c.names[0] = name
}

type holder struct {
	*counter
	inner *counter
	mu    sync.Mutex
}

func (h holder) hit() {
	h.total++
	h.inner.total++
}

func (c counter) shadow(n int) {
	{
		c := counter{}
		c.total = n
	}

	func(c *counter) {
		c.total = n
	}(&c)
}

func (counter) unnamed() {}

func plain(c counter) { c.total = 1 }
