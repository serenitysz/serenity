package sample

func plain(ok, other bool, a, b int) bool {
	if ok || !other {
		return true
	}

	ok = false

	return ok == other || a == b
}

// Only comparisons with a literal are simplified.
func logical(ok bool) bool {
	return ok && true
}
