package sample

func more(n int, s string) {
	switch n {
	case 1:
		println("one")
		fallthrough
	case 2:
		println("two")
	}

	// The comments are about one of the two.
	switch n {
	case 1: // The first one.
		fallthrough
	case 2:
		// The second one.
		fallthrough
	case 3:
		fallthrough // The third one.
	case /* four */ 4:
		fallthrough
	case 5:
		fallthrough
	// The sixth one.
	case 6:
		println("some")
	}

	// A default does not list any value.
	switch s {
	case "a":
		fallthrough
	default:
		println(s)
	case "b":
	}

	switch s {
	default:
		fallthrough
	case "a":
		println(s)
	}

	// Two conditions may be easier to read apart.
	switch {
	case n > 0 && s == "":
		fallthrough
	case n < 0 && s != "":
		println(n)
	}

	switch n {
	case 1:
	case 2:
	}

	switch n {
	}
}
