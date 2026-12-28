package sample

func fine(n int) int {
	if n > 0 {
		return 1
	}

	if n < 0 {
		n = -n
	} else {
		return 0
	}

	if n > 1 {
		n--
	} else if n > 2 {
		return 2
	} else {
		n++
	}

	if n > 1 {
		return 1
	} else if n > 2 {
		n++
	}

	if n > 5 {
		if n > 6 {
			return 6
		} else if n > 7 {
			return 7
		}
	} else {
		n++
	}

	if n > 8 {
	} else {
		n++
	}

	return n
}
