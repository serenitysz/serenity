package sample

import "errors"

func fine(n int, a, b, c bool) (int, error) {
	// It says already what to do when something is wrong.
	if n < 0 {
		return 0, errors.New("negative")
	}

	if a {
		n++
	} else {
		n--
	}

	// The block does not go on: this else is not needed at all.
	if a {
		return n, nil
	} else {
		println("not a")
		return 1, nil
	}
}

func others(n int, a, b, c bool, list []int) int {
	// An empty block is something else.
	if a {
	} else {
		return 1
	}

	// What comes after them would also run after the first one.
	if a {
		n++
	} else if b {
		n--
	} else {
		return 2
	}

	// The opposite needs && and ||, which is harder to read.
	if a && (b || c) {
		n++
	} else {
		return 3
	}

	if a || b && c || n > 3 {
		n++
	} else {
		return 4
	}

	if a && !(b || c) {
		n++
	} else {
		return 5
	}

	// The else is a path of its own.
	if a {
		n++
	} else {
		for _, m := range list {
			if m > n {
				n = m
			}
		}

		return n
	}

	if a {
		n++
	} else if b {
		return 6
	}

	return n
}

// Not every way out is one of the else.
func ways(n int, a bool) int {
	if a {
		n++
	} else {
		if n > 3 {
			return 3
		} else {
			panic("three")
		}
	}

	return n
}

// Five lines are fine, and so is an if with something after it.
func short(list []int, a bool) {
	for _, n := range list {
		if n > 3 {
			println(1)
			println(2)
			println(3)
			println(4)
			println(5)
		}
	}

	if a {
		println(1)
		println(2)
		println(3)
		println(4)
		println(5)
		println(6)
	}

	switch len(list) {
	case 1:
		// A break here could be taken for one of a loop.
		if a {
			println(1)
			println(2)
			println(3)
			println(4)
			println(5)
			println(6)
		}
	}
}
