package sample

import "os"

// A case with only a break says that there is nothing to do.
func lone(n int, c chan int) {
	switch n {
	case 1:
		break
	case 2: // Two is fine.
		break
	default:
		break
	}

	for range n {
		switch n {
		case 1:
			break
		case 2:
			println(n)
		}
	}

	select {
	case <-c:
		break
	default:
	}
}

// What comes after the select runs when the break does.
func goesOn(jobs, slots chan int, done chan bool) {
	for n := range jobs {
		select {
		case slots <- n:
		case <-done:
			break
		}

		if len(slots) == 0 {
			return
		}
	}

	for range 3 {
		if len(jobs) > 0 {
			select {
			case <-done:
				break
			case <-jobs:
			}
		}
	}
}

func inner(n int, list []int) {
outer:
	for _, m := range list {
		switch m {
		case 1:
			println("one")
			break outer
		case 2:
			println("two")
			continue
		case 3:
			if n > 3 {
				break
			}

			println("three")
		case 4:
			println("four")

			if n > 4 {
				println("more")
				break
			}
		case 5:
			for {
				println("five")
				break
			}
		case 6:
			println("six")
			fallthrough
		case 7:
			println("seven")
			goto end
		case 8:
			{
				println("eight")
				break
			}
		}
	}

end:
	println("end")
}

func labeled(n int) {
double:
	switch n {
	case 1:
		println("one")
		break double
	}
}

// What comes after the end of a case is dead code, which is something else.
func dead(n int) int {
	switch n {
	case 1:
		return 1
		break
	case 2:
		os.Exit(2)
		break
	case 3:
		panic("three")
		break
	}

	return n
}

func none(n int) {
	switch n {
	case 1:
	case 2:
		println("two")
	}

	switch {
	}
}
