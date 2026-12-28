package sample

import (
	"errors"
	"log"
	"os"
	"runtime"
)

var errMissing = errors.New("missing")

func remove(files map[string]int, name string) error {
	if files[name] == 0 {
		delete(files, name)
	} else {
		return errMissing
	}

	return nil
}

func loop(list []int, a, b bool) (sum int) {
	for _, n := range list {
		if a {
			// The usual way.
			sum++
		} else { // It is over.
			break
		}

		if !b {
			sum += n // All of them.
		} else {
			// The next one may do.
			continue
		}

		if a != b {
			sum -= n
			// Less than before.
		} else {
			sum++
			goto end
		}
	}

end:
	return sum
}

func exits(n int, text string) {
	if len(text) > 0 {
		println(text)
	} else {
		panic("empty")
	}

	if n <= 10 {
		println(n)
	} else {
		os.Exit(1)
	}

	if "a" < text {
		println("letters")
	} else {
		log.Fatalln("digits")
	}

	if n >= cap([]int(nil)) && !(text == "") && text != "b" {
		println("all")
	} else {
		runtime.Goexit()
	}

	if text == "c" ||
		text == "d" {
		println("one of them")
	} else {
		return
	}

	println("the end")
}

func chain(n int) (s string, err error) {
	if n > 10 {
		return "large", nil
	} else if n < 0 {
		panic("negative")
	} else if n != 5 {
		s = "small"
	} else {
		return "five", nil
	}

	if _, isLarge := err.(interface{ Large() }); isLarge {
		s += "!"
	} else {
		return s, err
	}

	return s, errMissing
}

// The names of the block are new at the end of a function too.
func last(list []string) {
	for _, s := range list {
		if s != "" {
			n := len(s)
			println(n)
		} else {
			println("empty")
			continue
		}
	}

	if len(list) == 0 {
		var first string
		println(first)
	} else {
		return
	}
}

func nested(n int, a, b bool) {
	if a {
		if b {
			n++
		} else {
			return
		}

		println(n)
	} else {
		println("not a")
		return
	}

	func() {
		if n == 3 {
			println("three")
		} else {
			return
		}

		println("still three")
	}()
}

// With a limit, an if that ends a function or a loop can be too long.
func long(list []int, done bool) {
	for _, n := range list {
		if n != 3 {
			println(1)
			println(2)
			println(3)

			println(4)
			// The last one.
			println(5)
		}
	}

	if !done {
		for _, n := range list {
			if n != 4 {
				println("a")
				println("b")
				println("c")
				println("d")
				println("e")
			}
		}
	}
}

// want 13 `the else ends with a return, so turn the condition around to leave early, and outdent this block`
// want 24 `the else ends with a break, so turn the condition around to leave early, and outdent this block`
// want 31 `the else ends with a continue, so turn the condition around to leave early, and outdent this block`
// want 38 `the else ends with a goto, so turn the condition around to leave early, and outdent this block`
// want 52 `the else ends with a call of panic, so turn the condition around to leave early, and outdent this block`
// want 58 `the else ends with a call of os.Exit, so turn the condition around to leave early, and outdent this block`
// want 64 `the else ends with a call of log.Fatalln, so turn the condition around to leave early, and outdent this block`
// want 70 `the else ends with a call of runtime.Goexit, so turn the condition around to leave early, and outdent this block`
// want 76 `the else ends with a return, so turn the condition around to leave early, and outdent this block`
// want 91 `the else ends with a return, so turn the condition around to leave early, and outdent this block`
// want 97 `the else ends with a return, so turn the condition around to leave early, and outdent this block`
// want 109 `the else ends with a continue, so turn the condition around to leave early, and outdent this block`
// want 118 `the else ends with a return, so turn the condition around to leave early, and outdent this block`
// want 127 `the else ends with a return, so turn the condition around to leave early, and outdent this block`
// want 128 `the else ends with a return, so turn the condition around to leave early, and outdent this block`
// want 141 `the else ends with a return, so turn the condition around to leave early, and outdent this block`
// want 154 `nothing comes after these 7 lines, so turn the condition around to leave early, and outdent this block`
// want 165 `nothing comes after these 9 lines, so turn the condition around to leave early, and outdent this block`
