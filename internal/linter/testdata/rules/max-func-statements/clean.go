package sample

import "sync"

// A comment is no statement, nor is a line: this one has 10 of them.
func atLimit(items []int) (n int) {
	var mu sync.Mutex

	mu.Lock()
	defer mu.Unlock()

	for _, item := range items {
		if item > 0 {
			n += item

			continue
		}

		println(
			item,
			n,
		)
	}

	n++

	return n
}

func empty() {}

func external(n int) int

// Neither the values before a body, nor a case, count.
func headers(n int) {
	for i, j := 0, 1; i < n; i, j = i+1, j*2 {
	}

	if m := n * 2; m > 3 {
	} else if m := n * 3; m > 4 {
	}

	switch m := n + 1; m {
	case 1:
	case 2:
	case 3:
	case 4:
	case 5:
	case 6:
	case 7:
	case 8:
	default:
	}

	{
	}

	{
		{
		}
	}
}

func fields() any {
	return struct {
		a, b, c, d, e, f, g, h, i, j, k int
	}{
		a: 1,
		b: 2,
		c: 3,
		d: 4,
		e: 5,
		f: 6,
		g: 7,
		h: 8,
		i: 9,
		j: 10,
		k: 11,
	}
}

// A literal outside of a function declaration is not one, and the next function starts from nothing.
var literal = func(n int) int {
	n++
	n++
	n++
	n++
	n++
	n++
	n++
	n++
	n++
	n++

	return n
}

func after() {
	println("a")
	println("b")
}
