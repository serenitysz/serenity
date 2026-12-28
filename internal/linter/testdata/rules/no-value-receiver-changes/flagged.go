package sample

type counter struct {
	total int
	names []string
}

func (c counter) add(n int) {
	c.total += n // want `the receiver is a copy, and nothing reads this change of c.total; use a pointer receiver`
}

func (c counter) reset() {
	c.total, c.names = 0, nil // want `the receiver is a copy, and nothing reads this change of c.total; use a pointer receiver` `the receiver is a copy, and nothing reads this change of c.names; use a pointer receiver`
}

func (c counter) next() {
	c.total++ // want `the receiver is a copy, and nothing reads this change of c.total; use a pointer receiver`
}

type stack []int

func (s stack) push(n int) {
	s = append(s, n) // want `the receiver is a copy, and nothing reads this change of s; use a pointer receiver`
}

func (c counter) all(list []int) {
	for _, n := range list {
		c.total = n // want `the receiver is a copy, and nothing reads this change of c.total; use a pointer receiver`
	}
}
