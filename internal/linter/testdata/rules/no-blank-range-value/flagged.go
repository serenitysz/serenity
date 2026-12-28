package sample

func loops(list []string, ch chan int, seq func(func() bool)) {
	for i, _ := range list { // want `leave _ out of the range; the loop does the same without it`
		println(i)
	}

	for _ = range list { // want `leave _ out of the range; the loop does the same without it`
		println("again")
	}

	for _, _ = range list { // want `leave _ out of the range; the loop does the same without it`
		println("again")
	}

	for _ = range ch { // want `leave _ out of the range; the loop does the same without it`
		println("again")
	}

	var i int
	for i, _ = range list { // want `leave _ out of the range; the loop does the same without it`
		println(i)
	}

	// want `leave _ out of the range; the loop does the same without it`
	for i, _ /* the text */ := range list {
		println(i)
	}

	// want `leave _ out of the range; the loop does the same without it`
	for i /* the index */, _ := range list {
		println(i)
	}
}
