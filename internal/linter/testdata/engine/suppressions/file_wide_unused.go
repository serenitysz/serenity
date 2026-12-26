// Package sample has nothing to suppress. // want `suppression for rule "prefer-inc-dec" does not match any issue`
//
// The warning is on the first line, not on the comment's own.
//
// @serenity-ignore-all prefer-inc-dec
package sample

func tidy(n int) int {
	n++

	return n
}
