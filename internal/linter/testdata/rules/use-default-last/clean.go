package sample

func last(n int, v any, c chan int) {
	switch n {
	case 1:
		println("one")
	default:
		println(n)
	}

	switch n {
	default:
		println(n)
	}

	switch n {
	case 1:
	case 2:
	}

	switch v.(type) {
	case int:
	default:
	}

	switch n {
	}

	// The order of the cases matters here.
	switch n {
	default:
		println(n)
		fallthrough
	case 1:
		println("one")
	}

	switch n {
	case 1:
		println("one")
		fallthrough
	default:
		println(n)
	case 2:
	}

	// A select is not a switch.
	select {
	default:
	case <-c:
	}
}
