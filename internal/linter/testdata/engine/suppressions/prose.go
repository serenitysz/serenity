package sample

// The //serenity:ignore comments of this package are described here, and //serenity:ignore-file
// too. Write `//serenity:ignore use-inc-dec: reason` above a line to keep it, or a range from
// "//serenity:ignore-start use-inc-dec: reason" to //serenity:ignore-end. The text of
// one, serenity:ignore use-inc-dec: reason, does nothing without its slashes.
//
//	//serenity:ignore use-inc-dec: an example in the documentation
//	n += 1 //serenity:ignore use-inc-dec: and one more
func prose(n int) int {
	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "prose"`

	return n
}

func afterSomething(n int) int {
	n += 1 //nolint:revive //serenity:ignore use-inc-dec: after the comment for another tool

	//nolint:revive //serenity:ignore use-inc-dec: the same, above the code
	n += 1

	n += 1 // the next one //serenity:ignore use-inc-dec: after words, in a line with code

	return n
}

// What is only text, or in code that somebody turned off, hides nothing of the line below.
func turnedOff(n int) int {
	// n += 1 //serenity:ignore use-inc-dec: with the code
	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "turnedOff"`

	// //serenity:ignore use-inc-dec: with the comment alone
	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "turnedOff"`

	/*
		//serenity:ignore use-inc-dec: in a block
		n += 1
	*/
	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "turnedOff"`

	// Write //serenity:ignore use-inc-dec: reason above the next line to keep it.
	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "turnedOff"`

	return n
}
