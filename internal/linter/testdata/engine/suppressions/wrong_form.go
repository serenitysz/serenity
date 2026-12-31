// @serenity-ignore-file no-empty-structs: as in the first versions // want `write "//serenity:ignore-file" instead of "// @serenity-ignore-file", so that go doc leaves it out`

package sample

type empty struct{}

// documented has a comment that go doc shows.
//
// @serenity-ignore use-inc-dec: for all of it // want `write "//serenity:ignore" instead of "// @serenity-ignore", so that go doc leaves it out`
func documented(n int) int {
	n += 1

	return n
}

// serenity:ignore use-inc-dec: with a space // want `write "//serenity:ignore" instead of "// serenity:ignore", so that go doc leaves it out`
func spaced(n int) int {
	n += 1

	return n
}

func otherForms(n int) int {
	n += 1 // @serenity-ignore use-inc-dec: at the end of the line // want `write "//serenity:ignore" instead of "// @serenity-ignore", so that go doc leaves it out`

	n += 1 //serenity-ignore use-inc-dec: with a dash // want `write "//serenity:ignore" instead of "//serenity-ignore", so that go doc leaves it out`

	n += 1 //serenity: ignore use-inc-dec: with a space inside // want `write "//serenity:ignore" instead of "//serenity: ignore", so that go doc leaves it out`

	n += 1 /// @serenity:ignore use-inc-dec: with one more slash // want `write "//serenity:ignore" instead of "/// @serenity:ignore", so that go doc leaves it out`

	n += 1 //nolint:revive // serenity:ignore use-inc-dec: after another comment // want `write "//serenity:ignore" instead of "// serenity:ignore", so that go doc leaves it out`

	n += 1 // the next one @serenity-ignore use-inc-dec: after words // want `write "//serenity:ignore" instead of "@serenity-ignore", so that go doc leaves it out`

	// want `write "//serenity:ignore" instead of "/* serenity:ignore", so that go doc leaves it out`
	/* serenity:ignore use-inc-dec: in a block */
	n += 1

	// @serenity-ignore-start use-inc-dec: these two // want `write "//serenity:ignore-start" instead of "// @serenity-ignore-start", so that go doc leaves it out`
	n += 1
	n += 1
	// @serenity-ignore-end // want `write "//serenity:ignore-end" instead of "// @serenity-ignore-end", so that go doc leaves it out`

	return n
}

// Only a person can fix these: a directive goes up to the end of its line, and has only one.
func byHand(n int) int {
	/* @serenity-ignore use-inc-dec: before the code */ n += 1 // want `write "//serenity:ignore" instead of "/* @serenity-ignore", so that go doc leaves it out; all of it goes in one line, with nothing after it`

	/*
		@serenity-ignore use-inc-dec: in a line of the block // want `write "//serenity:ignore" instead of "@serenity-ignore", so that go doc leaves it out; all of it goes in one line, with nothing after it`
	*/
	n += 1

	// @serenity-ignore use-inc-dec: a long reason, which goes // want `write "//serenity:ignore" instead of "// @serenity-ignore", so that go doc leaves it out; all of it goes in one line, with nothing after it`
	// on in the next line
	n += 1

	return n
}

// Other mistakes are reported too.
func moreThanOne(n int) int {
	n += 1 // serenity:ignore use-inc-dec // want `write "//serenity:ignore" instead of "// serenity:ignore", so that go doc leaves it out` `suppression has no reason; write one after a colon: "//serenity:ignore use-inc-dec: <reason>"`

	n++ // @serenity-ignore use-inc-dec: nothing // want `write "//serenity:ignore" instead of "// @serenity-ignore", so that go doc leaves it out` `suppression for rule "use-inc-dec" does not match any issue`

	return n
}
