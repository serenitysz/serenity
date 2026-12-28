package sample

type server struct{ open bool }

func plain(n int) int { // want `function "plain" has 11 statements; limit is 10`
	n++
	n++
	n++
	n++
	n++
	n++
	n++
	n++
	n++
	n++

	return n
}

// A statement with a body counts, and so do those in it.
func bodies(n int, items []int, c chan int) { // want `function "bodies" has 11 statements; limit is 10`
	if n > 0 {
		n--
	} else if n < 0 {
		n++
	} else {
		n = 1
	}

	for range items {
		n++
	}

	switch n {
	case 1:
		n++
	default:
		n--
	}

	select {
	case m := <-c:
		n = m
	default:
	}
}

// What a function literal has is part of the function that it is in, wherever the literal is.
func (s *server) literals(run func(func())) { // want `function "literals" has 12 statements; limit is 10`
	stop := func() { s.open = false }
	defer func() { stop() }()

	go func() {
		s.open = true
		println("open")
	}()

	run(func() {
		println("a")
		println("b")
		run(func() { println("c") })
	})
}

// A label counts with its statement, and a block as one more than those in it.
func labels(n int) { // want `function "labels" has 14 statements; limit is 10`
	{
		n++
		n++
	}

	{
		{
		}
	}

again:
	n++
	n++

loop:
	for {
		n--

		if n < 0 {
			break loop
		}

		if n == 3 {
			goto again
		}
	}

	return
}

func (s *server) types(value any) (err error) { // want `function "types" has 11 statements; limit is 10`
	const limit = 3

	var a, b int

	type pair struct{ a, b int }

	switch v := value.(type) {
	case int:
		a = v
		b = v
	case pair:
		a, b = v.a, v.b
	}

	if s.open && a > limit {
		println(b)
		println(a)
	}

	return nil
}
