package sample

// It still applies to the whole file, before and after it, with a warning.

func before(n int) int {
	n += 1

	return n
}

// @serenity-ignore-all prefer-inc-dec: too late // want `file-wide suppression for rule "prefer-inc-dec" must appear before the package declaration`

func after(n int) int {
	n += 1

	return n
}
