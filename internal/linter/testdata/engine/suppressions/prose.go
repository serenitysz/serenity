package sample

// The @serenity-ignore comments of this package are described here, and @serenity-ignore-all
// too. Write `@serenity-ignore prefer-inc-dec: reason` above a line to keep it.
func prose(n int) int {
	n += 1 //nolint:revive // @serenity-ignore prefer-inc-dec: after another comment

	/* @serenity-ignore prefer-inc-dec */
	n += 1

	// @serenity-ignore no-such-rule // want `suppression for rule "no-such-rule" does not match any issue`

	return n
}
