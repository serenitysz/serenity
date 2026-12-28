package sample

import "io"

func single(w io.Writer) {
	println("one import") // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
	print("twice")        // want `print may leave the language; use fmt.Fprint(os.Stderr, ...)`
}
