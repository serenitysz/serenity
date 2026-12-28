package sample

import (
	"regexp"
	"slices"
	"strings"
)

type options struct {
	done  bool
	names []string
}

var word = regexp.MustCompile("a+")

func fine(arg string, list []int, n int, done bool) bool {
	if !done && strings.Contains(arg, "=") {
		return true
	}

	if n > 2 && slices.Contains(list, n) && strings.Contains(arg, ":") {
		return true
	}

	return done || n < 0
}

// The order matters, or may do so.
func order(arg string, o *options, list []int, n, m int, x, y any, next func() string, texts chan string) bool {
	// Without the first operand, these can panic.
	if strings.Contains(arg, "a") && o.done {
		return true
	}

	if strings.Contains(arg, "b") && list[0] > 2 {
		return true
	}

	if strings.Contains(arg, "c") && n/m > 2 {
		return true
	}

	if strings.Contains(arg, "d") && 1<<n > 2 {
		return true
	}

	if strings.Contains(arg, "e") && x == y { // two slices
		return true
	}

	if strings.Contains(arg, "f") && x.(bool) {
		return true
	}

	// The call before it does more than answer.
	if strings.Contains(arg, next()) && n > 2 {
		return true
	}

	if strings.Contains(arg, <-texts) && n > 2 {
		return true
	}

	if slices.ContainsFunc(list, func(i int) bool { m++; return i > n }) && m > 2 {
		return true
	}

	return next() == "g" && n > 2
}

// How long these take is not known, or it is short.
func others(arg string, o options, n int, done bool) bool {
	if word.MatchString(arg) && done {
		return true
	}

	if strings.HasPrefix(arg, "a") && done {
		return true
	}

	if o.Contains(arg) && done {
		return true
	}

	// A call that goes through an empty text ends at once.
	if strings.Contains(arg, "b") && arg != "" {
		return true
	}

	strings := o

	return strings.Contains(arg) && done
}

func (o options) Contains(name string) bool {
	return slices.Contains(o.names, name)
}

// Only && and || leave out what comes after them.
func bits(list []int, n int) int {
	return slices.Index(list, n)&n | n
}
