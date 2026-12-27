// Package sample has nothing to suppress.
//
// @serenity-ignore-file use-inc-dec: gone // want `suppression for rule "use-inc-dec" does not match any issue`
package sample

func tidy(n int) int {
	n++

	return n
}
