package sample

func one(n int) {
	if n > 0 {
		println(n)
		return
	}

	println("none")
}

func last(n int) {
	switch n {
	case 1:
		println("one")
		return
	default:
		return
	}
}

func inLoop(list []int) {
	for _, n := range list {
		println(n)
		return
	}
}

func result() int {
	println("one")
	return 1
}

func named() (n int, err error) {
	n = 1
	return
}

func literal() func() (n int) {
	return func() (n int) {
		n++
		return
	}
}

// A label needs a statement.
func jump(n int) {
	if n > 0 {
		goto end
	}

	println(n)

end:
	return
}

func block() {
	{
		return
	}
}

// What comes after the end of a function is dead code, which is something else.
func dead(n int) {
	if n > 0 {
		panic("dead")
		return
	}

	for {
	}
	return
}

func empty() {}

func outside(n int)
