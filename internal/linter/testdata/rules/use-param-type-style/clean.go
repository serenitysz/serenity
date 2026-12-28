package other

import "context"

type size int

type shape struct{ width, height int }

func none() {}

func one(width int) {}

func short(width, height int) {}

func unnamed(int, int) {}

func differ(width int, height int64) {}

func apart(x int, name string, y int) {}

func variadic(first int, rest ...int) {}

func names(a size, b int) {}

func pointers(a *shape, b shape) {}

func directions(in <-chan int, out chan int, done chan<- int) {}

func lengths(a [2]int, b [3]int, c []int) {}

// A type of its own makes each of the lines easier to read.
func lines(
	ctx context.Context,
	width int,
	height int,
) {
}

func someLines(ctx context.Context, width int,
	height int) {
}

// The results have a rule of their own.
func results() (low int, high int) { return 1, 2 }

// So does everything that is not a parameter.
func types[K comparable, V comparable](key K, value V) {}

type point struct {
	x int
	y int
}

type getter interface {
	get(int, int) int
	set(name, value string)
}
