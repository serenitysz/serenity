package sample

// @serenity-ignore prefer-inc-dec, avoid-empty-structs: two rules
func lists(n int) int {
	type local struct{}

	n += 1

	return n
}

// @serenity-ignore prefer-inc-dec , avoid-empty-structs: only one of them // want `suppression for rule "avoid-empty-structs" does not match any issue`
func partly(n int) int {
	n += 1

	return n
}
