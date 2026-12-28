package sample

import (
	text "fmt"
	. "os"
)

var home = Getenv("HOME")

func renamed() {
	println(text.Sprint("other names")) // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
}
