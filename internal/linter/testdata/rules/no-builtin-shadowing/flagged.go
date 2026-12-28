package sample

import (
	copy "strings" // want `"copy" hides the predeclared function of the same name`
)

type error struct{} // want `"error" hides the predeclared type of the same name`

const iota = 1 // want `"iota" hides the predeclared constant of the same name`

var (
	max, limit = 1, 2 // want `"max" hides the predeclared function of the same name`
	nil        = 3    // want `"nil" hides the predeclared constant of the same name`
)

func print(text string) {} // want `"print" hides the predeclared function of the same name`

func longest(new []string, cap int) (len int) { // want `"new" hides the predeclared function of the same name` `"cap" hides the predeclared function of the same name` `"len" hides the predeclared function of the same name`
	for string := range new { // want `"string" hides the predeclared type of the same name`
		println(string)
	}

	real, imag := 1, 2                      // want `"real" hides the predeclared function of the same name` `"imag" hides the predeclared function of the same name`
	add := func(any int) int { return any } // want `"any" hides the predeclared type of the same name`
	return add(real) + imag + copy.Count("", "")
}

type set[comparable any] map[string]comparable // want `"comparable" hides the predeclared type of the same name`

func (append *store) close() {} // want `"append" hides the predeclared function of the same name`

// A := only declares the names that its block does not have yet.
func reassign(cap int) error { // want `"cap" hides the predeclared function of the same name`
	len, err := size() // want `"len" hides the predeclared function of the same name`
	len, last := size()
	cap, last2 := size()

	if len, err := size(); err == nil { // want `"len" hides the predeclared function of the same name`
		len, err := size() // want `"len" hides the predeclared function of the same name`
		println(len, err)
	}

	println(len, cap, last, last2)

	return err
}

func size() (int, error) { return 0, nil }
