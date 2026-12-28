package sample

import . "strings"

var Default, MaxSize = 1, 2

const Kilo = 1000

type Handler func(Name string) (Result int)

type Reader interface {
	Read(Buffer []byte) (Count int)
}

type Point struct {
	Label string
	Move  func(Delta int)
}

func External(Name string) (Result int)

func ToTitle(name string) (title string) {
	type Word struct{ Text string }

Loop:
	for _, part := range Fields(name) {
		word := Word{Text: part}
		title += word.Text

		if title == "" {
			continue Loop
		}
	}

	Default = len(title)

	return title
}

func generic[Key comparable, Value any](key Key, value Value) {}

// These have a capital letter in the field that they are from.

func solve(A [][]float64, X, Y []float64, N int) (R2 float64) {
	const (
		KB  = 1 << 10
		MiB = 1 << 20
	)

	Rn, Rd := N>>5, N&31
	X1, Y1 := X[0], Y[0]
	X1Y1, Δ, ΔX := X1*Y1, A[Rn][Rd], KB*MiB

	return X1Y1 + Δ + float64(ΔX)
}

// Another rule is about underscores.

func read() {
	const MAX_RETRIES = 3

	User_Name := MAX_RETRIES
	_ = User_Name
}
