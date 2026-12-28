package sample

import "fmt"

// Two ifs, a loop and an operator: with the function itself, that is the limit.
func atLimit(items []int) (n int) {
	for _, item := range items {
		if item > 0 && item < 10 {
			n++
		}
	}

	if n == 0 {
		return -1
	}

	return n
}

func empty() {}

func external(n int) int

// Neither the default, nor the statement of a switch or a select counts.
func defaults(n int, c chan int) {
	switch n {
	default:
	}

	switch any(n).(type) {
	default:
	}

	select {
	case <-c:
	default:
	}

	switch m := n * 2; m {
	case 0:
	default:
	}

	select {}
}

// These operators have no branch.
func operators(a, b int, c bool) bool {
	a &= b | a ^ b
	a, b = a<<1, b>>1

	return !c == (a < b) != (a >= b)
}

func jumps(n int) {
	goto end
end:
	defer println(n)
	fmt.Println(n)
	panic("done")
}

// A literal outside of a function declaration is not one, and the next function starts from nothing.
var literal = func(a, b, c, d, e, f bool) bool {
	if a || b || c || d || e || f {
		return true
	}

	return false
}

func after(a bool) bool {
	if a {
		return false
	}

	return true
}

type visitor interface {
	visit(n int) bool
}
