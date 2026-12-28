package sample

type queue struct{ items []int }

func ifs(a, b, c, d, e bool) int { // want `function "ifs" has a cyclomatic complexity of 6; limit is 5`
	if a {
		return 1
	} else if b {
		return 2
	} else if c {
		return 3
	} else {
		if d {
			return 4
		}
	}

	if e {
		return 5
	}

	return 0
}

// Each kind of loop counts once, with a condition or without one.
func loops(items []int, seq func(func(int) bool)) { // want `function "loops" has a cyclomatic complexity of 6; limit is 5`
	for {
		break
	}

	for i := 0; i < 3; i++ {
		println(i)
	}

	for len(items) > 0 {
		items = items[1:]
	}

	for range 3 {
	}

	for item := range seq {
		println(item)
	}
}

func operators(a, b, c, d, e, f bool) bool { // want `function "operators" has a cyclomatic complexity of 6; limit is 5`
	return a && b || (c && !(d || e)) && f
}

// A case counts once, however many values it has.
func cases(n int) string { // want `function "cases" has a cyclomatic complexity of 6; limit is 5`
	switch {
	case n < 0:
		return "negative"
	case n == 0:
		return "zero"
	}

	switch n {
	case 1, 2, 3:
		return "few"
	case 4, 5:
		return "some"
	case 6:
		fallthrough
	default:
		return "many"
	}
}

func (q *queue) types(value any) int { // want `function "types" has a cyclomatic complexity of 6; limit is 5`
	switch v := value.(type) {
	case int, uint:
		return 1
	case []int:
		return len(v)
	case nil:
		return 0
	case error:
		return 2
	case func() int:
		return v()
	default:
		return 3
	}
}

func channels(a, b chan int, done <-chan struct{}) { // want `function "channels" has a cyclomatic complexity of 6; limit is 5`
	for {
		select {
		case <-done:
			return
		case n := <-a:
			println(n)
		case b <- 1:
		}

		select {
		case <-b:
		default:
			return
		}
	}
}

// What a function literal has is part of the function that it is in.
func literals(items []int) { // want `function "literals" has a cyclomatic complexity of 6; limit is 5`
	visit := func(item int) {
		if item > 0 {
			println(item)
		}
	}

	defer func() {
		if err := recover(); err != nil {
			println(err)
		}
	}()

	go func() {
		for _, item := range items {
			func() {
				if item > 1 || item < -1 {
					visit(item)
				}
			}()
		}
	}()
}

func generic[T int | string](items []T, zero T) (n int) { // want `function "generic" has a cyclomatic complexity of 6; limit is 5`
	for _, item := range items {
		if item == zero {
			continue
		} else if item > zero && n < 3 || n > 5 {
			n++
		}
	}

	return n
}

func (*queue) label(items [][]int) { // want `function "label" has a cyclomatic complexity of 6; limit is 5`
outer:
	for _, list := range items {
		for _, item := range list {
			if item == 0 {
				continue outer
			}

			if item == 1 {
				break outer
			}

			if item == 2 {
				goto end
			}
		}
	}

end:
}
