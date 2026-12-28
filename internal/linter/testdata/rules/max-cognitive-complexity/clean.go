package sample

import "strings"

type tree struct {
	left, right *tree
	value       int
}

// The loop and its if count 1 + 2, and each operator once: that is the limit.
func atLimit(items []int) (n int) {
	for _, item := range items {
		if item > 0 && item < 10 || item == 20 {
			n++
		}
	}

	return n
}

func empty() {}

func external(n int) int

// A list of cases reads from the top to the bottom, so it counts once.
func name(month int) string {
	switch month {
	case 1:
		return "January"
	case 2:
		return "February"
	case 3:
		return "March"
	case 4:
		return "April"
	case 5:
		return "May"
	case 6:
		return "June"
	default:
		return ""
	}
}

// Returning early does not nest, so each if counts once.
func early(a, b, c, d, e bool) int {
	if a {
		return 1
	}

	if b {
		return 2
	}

	if c {
		return 3
	}

	if d {
		return 4
	}

	if e {
		return 5
	}

	return 0
}

// A break without a label, a return and a block of its own do not count.
func plain(items []int, a, b int) bool {
	for _, item := range items {
		if item == 0 {
			break
		}

		continue
	}

	{
		a &= b | a
	}

	return a < b == (b < 3)
}

// The method of another value is not this one, and neither is the function that a name shadows.
func (t *tree) walk(count func(int) int) {
	if t.left != nil {
		t.left.walk(count)
	}

	if t.right != nil {
		t.right.walk(count)
	}

	if t.value > 0 && t.value < 5 {
		count(t.value)
	}

	if t.value > 5 {
		walk(t)
	}
}

func walk(t *tree) {
	for t.value > 0 {
		if t.value == 2 || t.value == 3 {
			walk := func(*tree) {}
			walk(t.left)
		}

		t.value--
	}

	strings.ToUpper("a")
}

// A literal outside of a function declaration is not one, and the next function starts from nothing.
var literal = func(a, b, c bool) {
	if a {
		if b {
			if c {
				println(a)
			}
		}
	}
}

func after(a bool) bool {
	if a {
		return false
	}

	return true
}
