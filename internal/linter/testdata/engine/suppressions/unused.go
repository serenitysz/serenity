package sample

func unused(n int) int {
	n++ // @serenity-ignore prefer-inc-dec: already fixed // want `suppression for rule "prefer-inc-dec" does not match any issue`

	// The name of another rule, or of none, covers nothing.
	n += 1 // @serenity-ignore avoid-empty-structs // want `suppression for rule "avoid-empty-structs" does not match any issue` `use ++ or -- instead of += 1 or -= 1 for "n" in function "unused"`

	n -= 1 // @serenity-ignore preferIncDec: a config key // want `suppression for rule "preferIncDec" does not match any issue` `use ++ or -- instead of += 1 or -= 1 for "n" in function "unused"`

	return n
}
