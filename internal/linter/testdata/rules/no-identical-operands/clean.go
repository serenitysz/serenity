package sample

import "math"

type vector struct {
	x, y float64
	n    int
}

type number interface{ ~int | ~float64 }

// A number is not equal to itself when it is not one, and infinity minus itself is not zero.
func floats[T number](v vector, f float64, t T, unknown any) bool {
	if f != f || v.x != v.x || t != t {
		return true
	}

	return v.y-v.y != 0 || f/f != 1
}

func literals() bool {
	const zero = 0.0

	return math.NaN() == 0/zero && vector{} == vector{} && 1 == 1
}

// Each call can give another answer.
func calls(next func() int, ch chan int, r *random) bool {
	return next() == next() || <-ch == <-ch || r.next() < r.next() || next() > 1 && next() > 1
}

type random struct{ seed int }

func (r *random) next() int { r.seed++; return r.seed }

func twice(x int) int {
	return x*x + x + x<<x
}

func others(a, b vector) bool {
	return a.n == b.n && a.n == b.n+1 || a.n > 1 && b.n > 1
}

// Only the other package tells whether these are numbers.
func foreign(p geo.Point) bool { return p.Lat != p.Lat || p.At.X == p.At.X }
