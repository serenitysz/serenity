package sample

func over(n int) int { // want `function "over" has 21 lines; limit is 20`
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
	n++

	return n
}
