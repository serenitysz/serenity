package sample

func inline(n int) int {
	n += 1 // @serenity-ignore prefer-inc-dec: the end of the line

	// @serenity-ignore prefer-inc-dec
	n += 1

	// @serenity-ignore prefer-inc-dec: covers one line // want `suppression for rule "prefer-inc-dec" does not match any issue`

	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "inline"`

	n += 1 // @serenity-ignore prefer-inc-dec: covers this line and the next
	n += 1
	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "inline"`

	return n
}

// Each rule needs a suppression of its own.
type marker struct{} // @serenity-ignore avoid-empty-structs: a marker

/* @serenity-ignore avoid-empty-structs: any comment works */
type other struct{}
