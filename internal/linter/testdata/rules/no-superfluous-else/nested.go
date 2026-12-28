package sample

// Both elses would come out at once, and the block would have two of the same name.
func nested(a, b bool) {
	n := 1
	println(n)

	if a {
		return
	} else { // want `the if block ends with a return, so drop this else and outdent its code`
		println(2)

		if b {
			return
		} else { // want `the if block ends with a return, so drop this else and outdent its code`
			n := 3
			println(n)
		}
	}
}
