package sample

import (
	"errors"
	"log"
	"os"
)

var errZero = errors.New("zero")

func sign(n int) (int, error) {
	if n > 0 {
		return 1, nil
	} else { // want `the if block ends with a return, so drop this else and outdent its code`
		return -1, errZero
	}
}

func chain(n int) int {
	if n > 0 {
		return 1
	} else if n < 0 {
		return -1
	} else { // want `the if block ends with a return, so drop this else and outdent its code`
		// Nothing else is left.
		n++

		if n > 1 {
			n--
		}
	}

	return n
}

func loop(list []int) (sum int) {
	for _, n := range list {
		if n < 0 {
			continue
		} else { // want `the if block ends with a continue, so drop this else and outdent its code`
			sum += n
		}

		if n > 10 {
			break
		} else { // want `the if block ends with a break, so drop this else and outdent its code`
			sum++
		}

		if n > 5 {
			goto end
		} else { // want `the if block ends with a goto, so drop this else and outdent its code`
			sum++
		}
	}

end:
	return sum
}

func exits(n int) {
	switch n {
	case 1:
		if n > 0 {
			os.Exit(1)
		} else { // want `the if block ends with a call of os.Exit, so drop this else and outdent its code`
			println(n)
		}
	case 2:
		if n > 0 {
			log.Fatalln("two")
		} else { // want `the if block ends with a call of log.Fatalln, so drop this else and outdent its code`
			println(n)
		}
	}

	if n > 3 {
		panic("three")
	} else { // want `the if block ends with a call of panic, so drop this else and outdent its code`
	}
}

// The names of the else are new at the end of the function too.
func last(n int) {
	if n > 0 {
		return
	} else { // want `the if block ends with a return, so drop this else and outdent its code`
		m := n + 1
		println(m)
	}
}

func spaced(n int) int {
	if n > 0 {
		return 1
		// want `the if block ends with a return, so drop this else and outdent its code`
	} else {
		return 2
	}
}
