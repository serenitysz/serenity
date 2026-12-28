package sample

import "strings"

// A bool type of its own needs a conversion, and has no fix.
func convert(f flag, done bool) flag {
	if done {
		return true
	}

	return false
}

func back(f flag) bool {
	if f {
		return false
	}

	return true
}

func isOn(f *flag) (on flag) {
	if *f {
		on = true
	} else {
		on = false
	}

	return on
}

func (f flag) opposite() flag {
	if f {
		return false
	}

	return true
}

func calls(name string, next func() int, list []bool, x, y float64) bool {
	var hasPrefix bool

	// The type of what another package returns is not known here.
	if strings.HasPrefix(name, "a") {
		hasPrefix = true
	} else {
		hasPrefix = false
	}

	// The call would come before the one of the condition.
	if len(name) > 1 {
		list[next()] = true
	} else {
		list[next()] = false
	}

	// This one may change the length of the list.
	if next() > 1 {
		list[len(list)-1] = false
	} else {
		list[len(list)-1] = true
	}

	if hasPrefix {
		println("prefix")
	}

	// Both x < y and x >= y are false when one of them is NaN.
	if x < y {
		return false
	}

	return true
}

// want 7 `return the condition instead of choosing between true and false`
// want 15 `return the opposite of the condition instead of choosing between true and false`
// want 23 `assign the condition instead of choosing between true and false`
// want 33 `return the opposite of the condition instead of choosing between true and false`
// want 44 `assign the condition instead of choosing between true and false`
// want 51 `assign the condition instead of choosing between true and false`
// want 58 `assign the opposite of the condition instead of choosing between true and false`
// want 69 `return the opposite of the condition instead of choosing between true and false`
