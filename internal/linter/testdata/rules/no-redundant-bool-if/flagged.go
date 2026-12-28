package sample

import "strings"

func isAdult(age int) bool {
	if age >= 18 {
		return true
	}

	return false
}

func isChild(age int) bool {
	if age >= 18 {
		return false
	}
	return true
}

func branches(name string, done bool, seen map[string]bool) bool {
	if name == "" {
		return true
	} else {
		return false
	}
}

func opposites(name string, done bool) (ok bool) {
	if done {
		ok = false
	} else {
		ok = true
	}

	if !done {
		ok = false
	} else {
		ok = true
	}

	if name != "" {
		ok = true
	} else {
		ok = false
	}

	for range name {
		if len(name) > 0 {
			ok = false
		} else {
			ok = true
		}
	}

	check := func() bool {
		if name < "b" {
			return false
		}

		return true
	}

	return check()
}

type state struct {
	ready bool
	seen  map[string]bool
	flags []bool
}

func (s *state) update(name string, ready, done bool) bool {
	if ready && !done {
		s.ready = true
	} else {
		s.ready = false
	}

	if name == "a" || (done && ready) {
		s.seen[name] = true
	} else {
		s.seen[name] = false
	}

	_, ok := s.seen[name]

	switch name {
	case "a":
		if ok {
			return true
		}

		return false
	case "b":
		if strings.Contains(name, "b") &&
			strings.Contains(name, "c") {
			return true
		}
	}

	if name == "" {
		println("empty")
	}

	if s.seen[name] {
		return true
	}

	return false
}

// The variables are the same before and after a comparison of texts.
func upper(name string, list []bool, index map[string]int) {
	if strings.ToUpper(name) == name {
		list[index[name]] = true
	} else {
		list[index[name]] = false
	}
}

type set[T comparable] map[T]struct{}

func (s set[T]) has(v, w T) bool {
	if v == w {
		return true
	}

	return false
}

type flag bool

// The result of a comparison can have any bool type.
func named(n int) flag {
	if n > 1 {
		return true
	}

	return false
}

func generic[B ~bool](p, q point) (any, B) {
	first := func() any {
		if (p == point{1, 2}) {
			return true
		}

		return false
	}

	second := func() B {
		if p != q {
			return false
		}

		return true
	}

	return first(), second()
}

type point struct{ x, y int }

// want 6 `return the condition instead of choosing between true and false`
// want 14 `return the opposite of the condition instead of choosing between true and false`
// want 21 `return the condition instead of choosing between true and false`
// want 29 `assign the opposite of the condition instead of choosing between true and false`
// want 35 `assign the opposite of the condition instead of choosing between true and false`
// want 41 `assign the condition instead of choosing between true and false`
// want 48 `assign the opposite of the condition instead of choosing between true and false`
// want 56 `return the opposite of the condition instead of choosing between true and false`
// want 73 `assign the condition instead of choosing between true and false`
// want 79 `assign the condition instead of choosing between true and false`
// want 89 `return the condition instead of choosing between true and false`
// want 105 `return the condition instead of choosing between true and false`
// want 114 `assign the condition instead of choosing between true and false`
// want 124 `return the condition instead of choosing between true and false`
// want 135 `return the condition instead of choosing between true and false`
// want 144 `return the condition instead of choosing between true and false`
// want 152 `return the opposite of the condition instead of choosing between true and false`
