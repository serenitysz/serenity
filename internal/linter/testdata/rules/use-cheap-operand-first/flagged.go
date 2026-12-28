package sample

import (
	"bytes"
	"maps"
	"reflect"
	"slices"
	text "strings"
)

const limit = 3

func operands(arg string, list []int, n int, done bool) bool {
	if text.Contains(arg, "=") && !done {
		return true
	}

	if slices.Contains(list, n) || n < 0 {
		return true
	}

	if n > limit && text.Index(arg, ":") >= 0 && n+limit != 12 {
		return true
	}

	if len(text.Split(arg, ",")) > 2 && done || -text.Count(arg, "a") < n && done {
		return true
	}

	// The nearest one to the call is enough.
	if text.ToLower(arg) == "all" && len(list) > 2 && done {
		return true
	}

	if (text.TrimSpace(arg) == "") || (cap(list)-n < 2) || !(len(arg) <= 3) {
		return true
	}

	// One with parentheses is a part of the whole too.
	if (text.Contains(arg, "a") && done) && n > 1 {
		return true
	}

	return text.EqualFold(arg, "yes") &&
		(done || n == -1)
}

type set[K comparable, V comparable] struct {
	values map[K]V
	keys   []K
}

func (s *set[K, V]) equal(other *set[K, V], key K, strict bool, raw []byte, check func() bool) bool {
	same := maps.Equal(s.values, other.values) && strict

	switch {
	case reflect.DeepEqual(s.keys, other.keys) || !strict:
		return same
	case bytes.Equal(raw, nil) && (slices.Contains(s.keys, key) || strict):
		return true
	}

	// A call of its own stays the first one, and what can panic the last one.
	if check() && bytes.Count(raw, nil) > 2 && same && raw[0] == 'a' {
		return false
	}

	// Two calls that only answer are fine to pass.
	if slices.Contains(s.keys, key) && bytes.Contains(raw, []byte("a")) && strict {
		return false
	}

	// The call is a part of the first operand.
	return (same || slices.Index(s.keys, key) > 1) && strict
}

// want 14 `put !done before the call of text.Contains, which it can save`
// want 18 `put n < 0 before the call of slices.Contains, which it can save`
// want 22 `put n+limit != 12 before the call of text.Index, which it can save`
// want 26 `put done before the call of text.Split, which it can save` `put done before the call of text.Count, which it can save`
// want 31 `put len(list) > 2 before the call of text.ToLower, which it can save`
// want 35 `put (cap(list)-n < 2) before the call of text.TrimSpace, which it can save`
// want 40 `put done before the call of text.Contains, which it can save`
// want 45 `put (done || n == -1) before the call of text.EqualFold, which it can save`
// want 54 `put strict before the call of maps.Equal, which it can save`
// want 57 `put !strict before the call of reflect.DeepEqual, which it can save`
// want 59 `put strict before the call of slices.Contains, which it can save`
// want 64 `put same before the call of bytes.Count, which it can save`
// want 69 `put strict before the call of slices.Contains, which it can save`
// want 74 `put strict before the call of slices.Index, which it can save`
