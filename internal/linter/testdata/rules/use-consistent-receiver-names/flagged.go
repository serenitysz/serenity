package sample

type client struct{}

func (c *client) open() {}

func (cl *client) read() {} // want `receiver name "cl" should be "c", as in the other methods of its type`

func (c client) write() {}

func (client) kind() {}

func (_ client) name() {}

func (self client) close() {}

// The names of most methods win, and not those of the first ones.

type store[K comparable, V any] struct{}

func (st *store[K, V]) get() {} // want `receiver name "st" should be "s", as in the other methods of its type`

func (s *store[A, B]) set() {}

func (s *(store[K, V])) drop() {}

// When there are as many of each, those of the first do.

type list []int

func (l list) len() int { return len(l) }

func (x list) cap() int { return cap(x) } // want `receiver name "x" should be "l", as in the other methods of its type`
