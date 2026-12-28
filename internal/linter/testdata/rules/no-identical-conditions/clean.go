package sample

type reader struct{ at int }

func (r *reader) Next() bool { r.at++; return r.at < 3 }

// Each call can give another answer.
func read(r *reader, ch chan bool) int {
	switch {
	case r.Next():
		return 1
	case r.Next():
		return 2
	case <-ch:
		return 3
	case <-ch:
		return 4
	}

	if r.at > 1 {
		return 5
	} else if r.Next() {
		return 6
	} else if r.at > 1 {
		return 7
	}

	return 0
}

// The compiler finds two constants that are the same.
func tagged(n int, f func() int) int {
	switch n {
	case f():
		return 1
	case f():
		return 2
	}

	return 0
}

// The names are others.
func shadowed(a, b any) bool {
	if v, ok := a.(int); ok {
		return v > 0
	} else if v, ok := b.(int); ok {
		return v > 1
	}

	if a == nil {
		return true
	}

	if a == nil {
		return false
	} else {
		if a == nil {
			return true
		}
	}

	return false
}
