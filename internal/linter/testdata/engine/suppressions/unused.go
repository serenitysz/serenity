package sample

func unused(n int) int {
	n++ // @serenity-ignore use-inc-dec: already fixed // want `suppression for rule "use-inc-dec" does not match any issue`

	n += 1 // @serenity-ignore no-empty-structs: another rule // want `suppression for rule "no-empty-structs" does not match any issue` `use ++ or -- instead of += 1 or -= 1 for "n" in function "unused"`

	n -= 1 // @serenity-ignore preferIncDec: a config key // want `unknown rule "preferIncDec"; did you mean "use-inc-dec"?` `use ++ or -- instead of += 1 or -= 1 for "n" in function "unused"`

	return n
}
