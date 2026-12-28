package sample

import "strconv"

type point struct{ x, y int }

// Fixes that would change what a name or a comment means are left to people.
func manual(m map[string]int, k string, p point) (err error) {
	if n, ok := m[k]; ok { // want `the else ends with a return, so turn the condition around to leave early, and outdent this block`
		println(n)
	} else {
		return nil
	}

	if k != "a" { // want `the else ends with a return, so turn the condition around to leave early, and outdent this block`
		n := len(k)
		println(n)
	} else {
		return nil
	}

	// When it is "b", there is more to do.
	if k == "b" { // want `the else ends with a return, so turn the condition around to leave early, and outdent this block`
		println("more")
	} else {
		return nil
	}

	if k == "c" { // want `the else ends with a return, so turn the condition around to leave early, and outdent this block`
		println("c")
	} else {
		return nil
	} // Not c.

	if k == "d" { // want `the else ends with a return, so turn the condition around to leave early, and outdent this block`
		println("d")
	} else /* or */ {
		return nil
	}

	if /* e */ k == /* or f */ "e" { // want `the else ends with a return, so turn the condition around to leave early, and outdent this block`
		println("e")
	} else {
		return nil
	}

	if (p == point{1, 2}) { // want `the else ends with a return, so turn the condition around to leave early, and outdent this block`
		println("one, two")
	} else {
		return nil
	}

	if v, err := strconv.Atoi(k); err == nil { // want `the else ends with a return, so turn the condition around to leave early, and outdent this block`
		println(v)
	} else {
		return err
	}

	return nil
}

func same(list []int) {
	n := len(list)

	for range n {
		if n > 1 { // want `the else ends with a return, so turn the condition around to leave early, and outdent this block`
			n := n - 1
			println(n)
		} else {
			return
		}
	}

	if n > 2 { // want `the else ends with a return, so turn the condition around to leave early, and outdent this block`
		list := list[1:]
		println(len(list))
	} else {
		return
	}
}

// With numbers that can be NaN, both x < y and x >= y are false.
func floats(x, y float64, f func() float64) {
	if x < y { // want `the else ends with a return, so turn the condition around to leave early, and outdent this block`
		println("less")
	} else {
		return
	}

	if f() > 1 { // want `the else ends with a return, so turn the condition around to leave early, and outdent this block`
		println("one")
	} else {
		return
	}

	if x == y && x > 0 { // want `the else ends with a return, so turn the condition around to leave early, and outdent this block`
		println("same")
	} else {
		return
	}

	println("not less")
}
