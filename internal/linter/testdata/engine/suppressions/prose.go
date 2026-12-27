package sample

// The @serenity-ignore comments of this package are described here, and @serenity-ignore-file
// too. Write `@serenity-ignore prefer-inc-dec: reason` above a line to keep it, or a range from
// "@serenity-ignore-start prefer-inc-dec: reason" to @serenity-ignore-end.
func prose(n int) int {
	n += 1 //nolint:revive // @serenity-ignore prefer-inc-dec: after another comment

	/* @serenity-ignore prefer-inc-dec: in a block */
	n += 1

	/*
		@serenity-ignore prefer-inc-dec: on a line of its own
	*/
	n += 1

	// @serenity-ignored is another word.
	return n
}
