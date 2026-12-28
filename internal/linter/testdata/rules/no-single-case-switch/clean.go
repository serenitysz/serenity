package sample

func more(n int, v any, c chan int) {
	switch n {
	case 1:
		println("one")
	case 2:
		println("two")
	}

	switch n {
	case 1:
		println("one")
	default:
	}

	switch v.(type) {
	case int:
	case string:
		println("string")
	}

	// It lists the values better than an if.
	switch n {
	case 1, 3, 5:
		println("odd")
	}

	switch v.(type) {
	case int, uint:
		println("number")
	}

	switch n {
	default:
		println(n)
	}

	switch n {
	case 1:
	}

	switch n {
	}

	switch {
	}

	select {
	case <-c:
		println("one")
	}
}

// A break in an if would end something else.
func breaks(list []int) {
	for _, n := range list {
		switch n {
		case 1:
			if len(list) > 1 {
				break
			}

			println("one")
		}

	inner:
		switch n {
		case 1:
			for range list {
				break inner
			}
		}
	}
}
