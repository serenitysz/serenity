package sample

// It still applies to the whole file, before and after it, with a warning.

func before(n int) int {
	n += 1

	return n
}

// @serenity-ignore-file prefer-inc-dec: too late // want `a suppression for the file goes before the package clause`

func after(n int) int {
	n += 1

	return n
}
