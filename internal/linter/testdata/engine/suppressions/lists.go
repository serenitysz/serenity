package sample

// @serenity-ignore use-inc-dec, no-empty-structs: two rules
func lists(n int) int {
	type local struct{}

	n += 1

	return n
}

// @serenity-ignore use-inc-dec , no-empty-structs: only one of them // want `suppression for rule "no-empty-structs" does not match any issue`
func partly(n int) int {
	n += 1

	return n
}
