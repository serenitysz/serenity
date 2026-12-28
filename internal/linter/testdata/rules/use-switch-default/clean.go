package sample

import (
	"fmt"
	"log"
	"runtime"
)

func withDefault(n int, v any) {
	switch n {
	case 1:
		println("one")
	case 2:
		println("two")
	default:
		println(n)
	}

	switch n {
	default:
	case 1:
		println("one")
	case 2:
		println("two")
	}

	switch v.(type) {
	case int:
	case string:
	default:
	}
}

// What comes after the switch is for the other values.
func leaves(n int, list []int) (string, error) {
	switch n {
	case 1:
		return "one", nil
	case 2:
		panic("two")
	case 3:
		log.Fatal("three")
	case 4:
		if len(list) > 0 {
			return "four", nil
		} else {
			return "none", nil
		}
	case 5:
		fallthrough
	case 6:
		runtime.Goexit()
	case 7:
		for {
			println("forever")
		}
	}

outer:
	for _, m := range list {
		switch m {
		case 1:
			continue
		case 2:
			break outer
		case 3:
			goto end
		}

		switch m := any(m).(type) {
		case int:
			return fmt.Sprint(m), nil
		case string:
			return m, nil
		}
	}

end:
	return "", fmt.Errorf("unknown %d", n)
}

// With one case, a switch is an if, which needs no else.
func single(r rune, v any) (n int) {
	switch r {
	case 'a', 'e', 'i', 'o', 'u':
		n++
	}

	switch v.(type) {
	case int:
		n++
	}

	switch {
	}

	return n
}
