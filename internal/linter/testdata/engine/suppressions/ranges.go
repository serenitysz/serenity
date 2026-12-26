package sample

func ranges(n int) int {
	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "ranges"`

	// @serenity-ignore-start prefer-inc-dec: these three lines
	n += 1
	n -= 1
	n += 1
	// @serenity-ignore-end

	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "ranges"`

	return n
}

// @serenity-ignore-start prefer-inc-dec, avoid-empty-structs: both

type inBoth struct{}

// @serenity-ignore-end avoid-empty-structs

type inOne struct{} // want `struct "inOne" is empty; add fields or use an explicit marker type`

func inOneRange(n int) int {
	n += 1

	return n
}

// @serenity-ignore-end prefer-inc-dec

// @serenity-ignore-start prefer-inc-dec: outside
// @serenity-ignore-start avoid-empty-structs: inside

type nested struct{}

// @serenity-ignore-end

type afterNested struct{} // want `struct "afterNested" is empty; add fields or use an explicit marker type`

func stillOutside(n int) int {
	n += 1

	return n
}

// @serenity-ignore-end

// @serenity-ignore-end // want `"@serenity-ignore-end" closes nothing; no "@serenity-ignore-start" is open`

// @serenity-ignore-start prefer-inc-dec: unused // want `suppression for rule "prefer-inc-dec" does not match any issue`

// @serenity-ignore-end avoid-empty-structs // want `no "@serenity-ignore-start" is open for "avoid-empty-structs"`

// @serenity-ignore-end

// @serenity-ignore-start avoid-empty-structs: no end // want `"@serenity-ignore-start" has no "@serenity-ignore-end"; it covers up to the end of the file`

type toTheEnd struct{}
