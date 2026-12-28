package sample

import (
	"errors"
	"sync"
)

type state struct {
	mu    sync.Mutex
	name  string
	count int
	ratio float64
}

func (s *state) show(done bool, err error, bytes []byte) {
	println()                                       // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
	println("name", s.name, s.count, done, 'a', 07) // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
	print("name", s.name, s.count, "\n")            // want `print may leave the language; use fmt.Fprint(os.Stderr, ...)`
	print(s.name, s.count, done)                    // want `print may leave the language; use fmt.Fprint(os.Stderr, ...)`
	print(s.name, ": ", s.count, "/", len(bytes))   // want `print may leave the language; use fmt.Fprint(os.Stderr, ...)`
	println("ratio", s.ratio)                       // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
	println(1.5, 2i)                                // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
	println(err)                                    // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
	println(string(bytes), len(bytes), -s.count)    // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
	println(bytes)                                  // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
	println("a line break\n")                       // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
	println("a line break\n", 1)                    // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
	print("a line break\n")                         // want `print may leave the language; use fmt.Fprint(os.Stderr, ...)`
	println("100%")                                 // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
	print()                                         // want `print may leave the language; use fmt.Fprint(os.Stderr, ...)`

	defer println("done")   // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
	go print("a goroutine") // want `print may leave the language; use fmt.Fprint(os.Stderr, ...)`

	println( // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
		"first",  // one
		"second", // two
	)

	func() { print("a"); println(s.name) }() // want `print may leave the language; use fmt.Fprint(os.Stderr, ...)` `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`

	func() {
		fmt := errors.New("hidden")
		println("hidden") // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
		_ = fmt
	}()
}
