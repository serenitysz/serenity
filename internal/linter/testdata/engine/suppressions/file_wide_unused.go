// Package sample has nothing to suppress.
//
// @serenity-ignore-file prefer-inc-dec: gone // want `suppression for rule "prefer-inc-dec" does not match any issue`
package sample

func tidy(n int) int {
	n++

	return n
}
