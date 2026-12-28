package sample

func fine(name string, done, ready bool, seen map[string]bool) (bool, error) {
	if done {
		return true, nil
	}

	return false, nil
}

func same(n int) bool {
	if n > 0 {
		return true
	}

	return true
}

// The last one of several looks like the others on purpose.
func guards(n int, name string) bool {
	if n == 1 {
		return true
	}

	if name == "a" {
		return true
	}

	return false
}

func loops(list []int) bool {
	if len(list) > 0 {
		for _, n := range list {
			if n > 0 {
				return true
			}
		}
	}

	if len(list) == 1 {
		return true
	}

	return false
}

func others(n int, name string, done, ready bool) (ok, all bool) {
	if ok := n > 1; ok {
		all = true
	} else {
		all = false
	}

	if n > 1 {
		ok = true
	} else if n > 2 {
		ok = true
	} else {
		ok = false
	}

	if n > 1 {
		ok = true
	} else {
		all = false
	}

	if n > 1 {
		ok = true
		println(n)
	} else {
		ok = false
	}

	if n > 1 {
		ok = true
	}

	ok = false

	if n > 1 {
		ok = done
	} else {
		ok = false
	}

	if n > 1 {
		ok, all = true, false
	} else {
		ok, all = false, true
	}

	return ok, all
}

// The opposite is harder to read than the if.
func groups(n int, done, ready bool) bool {
	if done && ready || n > 1 {
		return false
	}

	return true
}

// A comment has the reason for one of the values.
func reasons(n int, done bool) (ok bool) {
	if n > 1 {
		// Two is enough.
		ok = true
	} else {
		ok = false
	}

	if done { // It is over.
		ok = true
	} else {
		ok = false
	}

	if n > 2 {
		return true
	}

	// Nothing more to look at.
	return false
}

func behind(n int) bool {
	if n > 2 {
		return true
	}

	return false // It is too small.
}

func labels(n int) bool {
again:
	if n > 2 {
		return true
	}

	if n < 0 {
		n = -n
		goto again
	}

	switch {
	case n > 1:
		if n == 2 {
			return true
		}
	}

	return false
}
