// Package numbers has functions with the numbers that the definitions of gocyclo and gocognit give them, worked
// out by hand: TestNumbers compares them with those of the rules. A line has what it adds to the cyclomatic
// complexity, which starts at 1, and to the cognitive one.
package numbers

import "fmt"

type stack[T any] struct {
	items []T
	next  *stack[T]
}

// cyclomatic 1, cognitive 0, statements 0
func empty() {}

// cyclomatic 1, cognitive 0, statements 3
func straight(a, b int) int {
	a += b
	b = a << 1 & 3

	return a ^ b
}

// cyclomatic 4, cognitive 7, statements 7
func sumOfPrimes(max int) int {
	total := 0

outer:
	for i := 1; i <= max; i++ { // 1, 1
		for j := 2; j < i; j++ { // 1, 2
			if i%j == 0 { // 1, 3
				continue outer // 0, 1
			}
		}

		total += i
	}

	return total
}

// cyclomatic 4, cognitive 1, statements 5
func words(n int) string {
	switch n { // 0, 1
	case 1: // 1, 0
		return "one"
	case 2: // 1, 0
		return "a couple"
	case 3: // 1, 0
		return "a few"
	default:
		return "lots"
	}
}

// cyclomatic 5, cognitive 4, statements 6
func grades(n int) string {
	if n > 90 { // 1, 1
		return "a"
	} else if n > 80 { // 1, 1
		return "b"
	} else if n > 70 { // 1, 1
		return "c"
	} else if n > 60 { // 1, 1
		return "d"
	}

	return "f"
}

// cyclomatic 3, cognitive 4, statements 4
func nestedElse(a, b bool) {
	if a { // 1, 1
		println(a)
	} else { // 0, 1
		if b { // 1, 2
			println(b)
		}
	}
}

// cyclomatic 5, cognitive 7, statements 6
func elseOfElse(a, b, c bool) {
	if a { // 1, 1
		println(a)
	} else if b { // 1, 1
		println(b)
	} else { // 0, 1
		for c { // 1, 2
			println(c)
		}

		if c := a; c { // 1, 2
		}
	}
}

// cyclomatic 7, cognitive 5, statements 3
func operators(a, b, c, d, e bool) bool {
	if a && b && c || d && !(e || a) { // 1 + 5, 1 + 3 + 1
		return true
	}

	return false
}

// cyclomatic 5, cognitive 3, statements 1
func parentheses(a, b, c, d, e bool) bool {
	return (a && b) || ((c || d) && e) // 4, 3
}

// cyclomatic 5, cognitive 3, statements 1
func comparisons(a, b, c, d bool, n int) bool {
	return (a && b) == (c && d) || n > 0 && a != b // 4, 3
}

// cyclomatic 5, cognitive 4, statements 3
func inArguments(a, b, c, d bool) {
	fmt.Println(a && b, c || d)          // 2, 2
	_ = []bool{a && b}                   // 1, 1
	_ = map[bool]int{!(a || b): 1}[true] // 1, 1
}

// cyclomatic 4, cognitive 7, statements 8
func literals(items []int) func() {
	visit := func(item int) {
		if item > 0 { // 1, 2
			println(item)
		}
	}

	return func() {
		for _, item := range items { // 1, 2
			visit(item)
		}

		func() {
			for { // 1, 3
			}
		}()
	}
}

// cyclomatic 3, cognitive 3, statements 6
func deferred() (err error) {
	defer func() {
		if r := recover(); r != nil { // 1, 2
			err = fmt.Errorf("panic: %v", r)
		}
	}()

	go func(ok bool) {
		println(ok && err == nil) // 1, 1
	}(true)

	return nil
}

// cyclomatic 4, cognitive 6, statements 8
func jumps(n int) {
	goto check // 0, 1

again:
	n--

check:
	if n > 0 { // 1, 1
		goto again // 0, 1
	}

	for range n { // 1, 1
		if n == 1 { // 1, 2
			break
		}

		continue
	}
}

// cyclomatic 6, cognitive 7, statements 6
func selects(a, b chan int, done chan struct{}) int {
loop:
	for { // 1, 1
		select { // 0, 2
		case n, ok := <-a: // 1, 0
			if ok { // 1, 3
				return n
			}
		case b <- 1: // 1, 0
		case <-done: // 1, 0
			break loop // 0, 1
		default:
		}
	}

	return 0
}

// cyclomatic 5, cognitive 3, statements 5
func types(value any) string {
	switch v := value.(type) { // 0, 1
	case nil, int, uint: // 1, 0
		return "number"
	case string: // 1, 0
		if v == "" { // 1, 2
			return "empty"
		}
	case error: // 1, 0
	}

	return "other"
}

// cyclomatic 5, cognitive 5, statements 6
func headers(items []int, more func() []int) {
	if n := func() int {
		if len(items) > 3 { // 1, 2
			return 3
		}

		return 0
	}(); n > 0 && n < 9 { // 1 + 1, 1 + 1
	}

	for range func() []int { return items }() { // 1, 1
	}
}

// cyclomatic 3, cognitive 3, statements 5
func fibonacci(n int) int {
	if n < 2 { // 1, 1
		return n
	}

	if n == 2 { // 1, 1
		return 1
	}

	return fibonacci(n-1) + fibonacci(n-2) // 0, 1
}

// cyclomatic 2, cognitive 2, statements 3
func (s *stack[T]) len() int {
	if s == nil { // 1, 1
		return 0
	}

	return len(s.items) + s.len() // 0, 1
}

// cyclomatic 2, cognitive 1, statements 3
func (s *stack[T]) depth() int {
	if s.next == nil { // 1, 1
		return 0
	}

	return 1 + s.next.depth() // it is that of another value
}

// cyclomatic 2, cognitive 1, statements 5
func shadowed(n int) {
	{
		shadowed := func(int) {}
		shadowed(n)
	}

	for range n { // 1, 1
		println(n)
	}
}

// cyclomatic 2, cognitive 2, statements 3
func generic[K comparable, V any](m map[K]V) int {
	for k := range m { // 1, 1
		delete(m, k)
	}

	return generic[K, V](m) // 0, 1
}

// cyclomatic 3, cognitive 3, statements 4
func (stack[T]) blocks(a bool) {
	{
		if a { // 1, 1
			{
				for a { // 1, 2
				}
			}
		}
	}
}

// cyclomatic 5, cognitive 3, statements 4
func caseValues(n int, ok bool) {
	switch { // 0, 1
	case n > 0 && ok: // 1 + 1, 1
		println(n)
	case func() bool { return ok || n < 0 }(): // 1 + 1, 1
		println(ok)
	}
}

// cyclomatic 1, cognitive 0, statements 0
func external(n int) int
