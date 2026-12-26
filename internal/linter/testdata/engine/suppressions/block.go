package sample

// block has the comment among the lines of its documentation.
//
// @serenity-ignore prefer-inc-dec: covers the function, all of it
//
// More documentation.
func block(n int) int {
	n += 1

	if n > 0 {
		n -= 1
	}

	return n
}

func blocks(n int) int {
	// @serenity-ignore prefer-inc-dec: covers the statement, its other branch included
	if n > 0 {
		n += 1
	} else {
		n -= 1
	}

	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "blocks"`

	switch n {
	// @serenity-ignore prefer-inc-dec: covers the case
	case 1:
		n += 1
		n -= 1
	case 2:
		n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "blocks"`
	}

	if n > 1 {
		n++
		// @serenity-ignore prefer-inc-dec: covers the line of the brace // want `suppression for rule "prefer-inc-dec" does not match any issue`
	} else if n > 0 {
		n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "blocks"`
	}

	// @serenity-ignore prefer-inc-dec: covers the loop and its label
loop:
	for {
		n += 1

		break loop
	}

	return n
}

// @serenity-ignore avoid-empty-structs: covers the group
type (
	first struct{}

	second struct{}
)

type (
	// @serenity-ignore avoid-empty-structs: covers one type
	third struct{}

	fourth struct{} // want `struct "fourth" is empty; add fields or use an explicit marker type`
)

// @serenity-ignore avoid-empty-structs: the upper of two comments works too
// @serenity-ignore prefer-inc-dec: and so does the lower one
var stacked = func(n int) int {
	type local struct{}

	n += 1

	return n
}
