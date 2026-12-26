package sample

// The doc comment does not count: atLimit has 20 lines.
func atLimit(n int) int {
	n++
	n++
	n++
	n++
	n++

	// Blank lines and comments count.

	n++
	n++
	n++
	n++
	n++
	n++
	n++
	n++

	return n
}

func external() int
