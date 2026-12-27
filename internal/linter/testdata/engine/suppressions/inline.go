package sample

func inline(n int) int {
	n += 1 // @serenity-ignore use-inc-dec: the end of the line

	// @serenity-ignore use-inc-dec: the line above
	n += 1

	// @serenity-ignore use-inc-dec: a blank line // want `suppression covers no code; put it right above the code, without a blank line between them, or at the end of its line`

	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "inline"`

	n += 1 // @serenity-ignore use-inc-dec: covers only this line
	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "inline"`

	/* @serenity-ignore use-inc-dec: any comment works */
	n += 1
	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "inline"`

	return n
}

// Each rule needs a suppression of its own.
type marker struct{} // @serenity-ignore no-empty-structs: a marker

/* @serenity-ignore no-empty-structs: at the top level too */
type other struct{}

// @serenity-ignore no-empty-structs: the last line // want `suppression covers no code; put it right above the code, without a blank line between them, or at the end of its line`
