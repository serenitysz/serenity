package sample

func split(sum int) (x, y int) {
	x = sum / 2
	if x == 0 {
		return // want `avoid bare returns in function "split"`
	}

	y = sum - x

	return // want `avoid bare returns in function "split"`
}

func outer() {
	parse := func() (err error) {
		return // want `avoid bare returns in function "anonymous function"`
	}

	_ = parse()

	return
}
