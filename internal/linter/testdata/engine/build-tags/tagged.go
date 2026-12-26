//go:build ignore

// Files are linted whatever platform or tags they are for, and a fix keeps the constraint.

package main

func main() {
	n := 0
	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "main"`
	println(n)
}
