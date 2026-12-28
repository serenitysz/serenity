package sample

func ifs(a, b, c, d bool) {
	if a {
		if b {
			if c {
				if d { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
					println(d)
				}
			}
		}
	}
}

// Only the first statement that is too deep has an issue, and not those inside it.
func deeper(n int) {
	for {
		for {
			for {
				if n > 0 { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
					if n > 1 {
						for {
							println(n)
						}
					}
				}

				switch n { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
				case 1:
					if n > 2 {
						return
					}
				}
			}
		}
	}
}

func kinds(n int, items []int, value any, c chan int) {
	if n > 0 {
		for range items {
			switch n {
			case 1:
				for n > 1 { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
				}
			case 2:
				for range items { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
				}
			case 3:
				switch { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
				}
			case 4:
				switch value.(type) { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
				}
			default:
				select { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
				case <-c:
				}
			}
		}
	}
}

// Each statement that can be around another one counts.
func around(n int, items []int, value any, c chan int) {
	select {
	case <-c:
		switch value.(type) {
		case int:
			for i := 0; i < n; i++ {
				if i > 0 { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
					println(i)
				}
			}
		}
	default:
	}
}

// An else if is as deep as its if, and so is what they have.
func chains(a, b, c, d bool) {
	if a {
	} else if b {
		if c {
		} else {
			if d {
				if a { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
				} else if b {
					println(b)
				} else {
					println(c)
				}
			}
		}
	}
}

// A label and a block of its own are not control flow, and what is in them is.
func labels(items []int) {
outer:
	for range items {
	inner:
		for range items {
			{
				for range items {
				last:
					for range items { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
						break last
					}

					continue inner
				}
			}
		}

		break outer
	}
}

type client struct{ open bool }

// A function literal starts again, and so does what comes after it.
func (c *client) literals(a, b bool) {
	if a {
		if b {
			run := func() {
				if a {
					for {
						for {
							if b { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
								println(b)
							}
						}
					}
				}
			}

			if c.open {
				run()

				if a { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
					println(a)
				}
			}
		}
	}
}

func generic[T any](items [][][][]T) {
	for _, a := range items {
		for _, b := range a {
			for _, c := range b {
				for range c { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
				}
			}
		}
	}
}

var literal = func(a, b bool) {
	for {
		if a {
			for {
				if b { // want `control flow is nested too deeply; limit is 3, so return early or move this to a function`
					return
				}
			}
		}
	}
}
