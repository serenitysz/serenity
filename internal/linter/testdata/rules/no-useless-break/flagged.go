package sample

import "fmt"

func kind(n int, v any) string {
	s := "other"

	switch n {
	case 1:
		s = "one"
		break
	case 2, 3:
		s = "few"

		// Nothing else to do.
		break
	default:
		if n > 100 {
			s = "many"
		}

		break
	}

	switch v := v.(type) {
	case string:
		s = v
		break
	case fmt.Stringer:
		s = v.String()
		break // want `the case ends here anyway, so drop this break`
	}

	return s
}

func receive(a, b chan int) {
	select {
	case n := <-a:
		println(n)
		break
	case b <- 1:
	default:
		println("none")
		break
	}
}

// In a loop, the break may have been meant for it.
func loop(list chan int, done chan bool) {
	for n := range list {
		switch {
		case n > 10:
			println("large")
			break
		case n > 5:
			func() {
				switch n {
				case 6:
					println("six")
					break
				}
			}()
		}

		select {
		case <-done:
			break
		default:
			println(n)
			break
		}
	}

	for {
		select {
		case n := <-list:
			println(n)
		case <-done:
			println("done")
			break
		}

		println("next")
	}
}

func nested(list []int) {
	for range 3 {
		if len(list) > 0 {
			switch list[0] {
			case 1:
				println("one")
				break // want `this break ends the switch, not the loop, and the case ends here anyway; drop it, or leave the loop with a label or a return`
			}
		}
	}
}

type set[T comparable] map[T]bool

func (s set[T]) has(v T) (found bool) {
	switch {
	case s[v]:
		found = true
		{
			println("found")
		}
		break
	case len(s) == 0:
		for {
			break
		}
		break
	}

	return found
}

// want 11 `the case ends here anyway, so drop this break`
// want 16 `the case ends here anyway, so drop this break`
// want 22 `the case ends here anyway, so drop this break`
// want 28 `the case ends here anyway, so drop this break`
// want 41 `the case ends here anyway, so drop this break`
// want 45 `the case ends here anyway, so drop this break`
// want 55 `this break ends the switch, not the loop, and the case ends here anyway; drop it, or leave the loop with a label or a return`
// want 61 `the case ends here anyway, so drop this break`
// want 68 `this break ends the select, not the loop, and the case ends here anyway; drop it, or leave the loop with a label or a return`
// want 71 `this break ends the select, not the loop, and the case ends here anyway; drop it, or leave the loop with a label or a return`
// want 81 `this break ends the select, not the loop, and the case ends here anyway; drop it, or leave the loop with a label or a return`
// want 109 `the case ends here anyway, so drop this break`
// want 114 `the case ends here anyway, so drop this break`
