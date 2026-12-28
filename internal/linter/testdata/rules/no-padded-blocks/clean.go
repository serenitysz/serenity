package other

import "fmt"

type shape interface {

	// A block has code, and a type does not.
	area() int
}

type square struct {
	side int
}

const (
	one = 1
)

func nothing() {}

func noBody(n int) int

func onlyAComment() {
	// Nothing to do.
}

func (s square) area() int { return s.side * s.side }

func inside(n int) int {
	n++

	// In the middle, an empty line keeps two things apart.

	return n
}

func afterTheBrace(n int) int { // About the whole block.
	if n > 0 { /* a comment that can go on in the next line */

		return n
	}

	return 0
}

func onlyInTheLine() { // Nothing to do.
}

// Without the empty line, the code would start in the middle of what is above it.
func longHeaders(first, second int,
	third int) int {

	if first > second &&
		second > third {

		return first
	}

	for i := range fmt.Sprint(first,
		second) {

		fmt.Println(i)
	}

	return third
}

func clauses(n int, c chan int) {
	switch n {
	case 1:

		fmt.Println(1)

	case 2:

		fmt.Println(2)
	}

	select {
	case <-c:

		fmt.Println(3)

	default:
	}
}

func texts() string {
	list := []string{

		"a literal has no code",
	}

	return `

	` + list[0] + `

`
}
