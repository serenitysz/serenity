package sample

import (
	"fmt"
	"net/http"
)

type list[T any] struct{ items []T }

// want `drop the empty line at the start of this block`
func start(n int) int {

	return n
}

func end(n int) int {
	return n

} // want `drop the empty line at the end of this block`

// want `drop the empty line at the start of this block`
func both(n int) int {

	return n

} // want `drop the empty line at the end of this block`

// want `drop the empty line at the start of this block`
func (l *list[T]) add(item T) {

	l.items = append(l.items, item)
}

// The header takes several lines, but none of them is as far to the right as the code.
// want 39 `drop the empty line at the start of this block`
func severalLines(
	first int,
	second int,
) int {

	return first + second
}

func comments(n int) int {
	// want `drop the empty line at the start of this block`
	if n > 0 {

		// This says something about the code.
		n--
	}

	for n > 5 {
		n--
		// So does this.

	} // want `drop the empty line at the end of this block`

	// want `drop the empty line at the start of this block`
	{

		/* The only thing in the block. */

	} // want `drop the empty line at the end of this block`

	return n
}

func ifs(n int) int {
	// want `drop the empty line at the start of this block`
	if n > 0 {

		return 1
	} else if n < 0 {
		return -1

	} else { // want `drop the empty line at the end of this block`
		return 0

	} // want `drop the empty line at the end of this block`
}

func elses(n int) int {
	if n > 0 {
		return 1
		// want `drop the empty line at the start of this block`
	} else if n < 0 {

		return -1
		// want `drop the empty line at the start of this block`
	} else {

		return 0
	}
}

func loops(items []int) {
	// want `drop the empty line at the start of this block`
	for i := 0; i < 5; i++ {

		fmt.Println(i)
	}

	// want `drop the empty line at the start of this block`
	for _, item := range items {

		fmt.Println(item)

	} // want `drop the empty line at the end of this block`

	// want `drop the empty line at the start of this block`
	for range 3 {

		fmt.Println()
	}
}

func clauses(n int, v any, c chan int) {
	// want `drop the empty line at the start of this block`
	switch n {

	case 1:
		fmt.Println(1)

	} // want `drop the empty line at the end of this block`

	switch v.(type) {
	case int:

		fmt.Println(1)

	default:
		fmt.Println(2)

	} // want `drop the empty line at the end of this block`

	// want `drop the empty line at the start of this block`
	select {

	case <-c:
	}
}

func literals() http.HandlerFunc {
	done := func() {
		fmt.Println("done")

	} // want `drop the empty line at the end of this block`

	defer done()

	// want `drop the empty line at the start of this block`
	return func(w http.ResponseWriter, _ *http.Request) {

		fmt.Fprintln(w, "ok")

	} // want `drop the empty line at the end of this block`
}

// want `drop the empty line at the start of this block`
func nested(n int) {

	// want `drop the empty line at the start of this block`
	if n > 0 {

		// want `drop the empty line at the start of this block`
		if n > 1 {

			fmt.Println(n)

		} // want `drop the empty line at the end of this block`

	} // want `drop the empty line at the end of this block`

} // want `drop the empty line at the end of this block`

// want `drop the empty line at the start of this block`
func число(n int) int {

	return n

} // want `drop the empty line at the end of this block`

func labelled(items []int) {
	// want 186 `drop the empty line at the start of this block`
loop:
	for _, item := range items {

		if item > 0 {
			continue loop
		}
	}
}

// want `drop the empty line at the start of this block`
func afterTheBrace(n int) int { // About the whole block.

	// want `drop the empty line at the start of this block`
	if n > 0 { // and this too

		return n

	} // want `drop the empty line at the end of this block`

	return 0
}

func onlyInTheLine() { // Nothing to do.

} // want `drop the empty line at the end of this block`
