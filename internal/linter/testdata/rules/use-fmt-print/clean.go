package sample

import (
	"fmt"
	"os"
)

type printer struct{}

func (printer) println(args ...any) {}

func fine(p printer, print func(string)) {
	fmt.Fprintln(os.Stderr, "fine")
	p.println("a method")
	print("a parameter")

	println := func(text string) {}
	println("a variable")
}
