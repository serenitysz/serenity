// What looks like a comment in a string is code, so this file has one line of comments.
package sample // want `comment density is 4 percent; at least 5 expected`

const url = "https://example.com/*"

var end = "*/"

var text = `
// a string
/* and another line of it */
// each of them is a line of code
`

func add(a, b int) int {
	return a + b
}

func sub(a, b int) int {
	return a - b
}

func mul(a, b int) int {
	return a * b
}

func div(a, b int) int {
	return a / b
}

func mod(a, b int) int {
	return a % b
}

func and(a, b int) int {
	return a & b
}

func or(a, b int) int {
	return a | b
}

func xor(a, b int) int {
	return a ^ b
}

func min(a, b, c int) int {
	return a
}

func max(a, b, c int) int {
	return b
}

func not(a bool, b int) bool {
	return !a
}
