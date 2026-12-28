package sample

import "io"

type shape struct{}

func two() (low, high int) { return 1, 2 } // want `results "low" and "high" share a type; write it after each name`

func three() (x, y, z int) { return 1, 2, 3 } // want `results "x" and "z" share a type; write it after each name`

func twoGroups() (first, last string, x, y int, err error) { return "", "", 1, 2, nil } // want `results "first" and "last" share a type; write it after each name` `results "x" and "y" share a type; write it after each name`

func blank() (_, _ int) { return 1, 2 } // want `results "_" and "_" share a type; write it after each name`

func (shape) method() (in, out io.Reader) { return nil, nil } // want `results "in" and "out" share a type; write it after each name`

func generic[T any]() (a, b []T) { return nil, nil } // want `results "a" and "b" share a type; write it after each name`

func число() (ширина, высота int) { return 1, 2 } // want `results "ширина" and "высота" share a type; write it after each name`

func noBody() (a, b int) // want `results "a" and "b" share a type; write it after each name`

func comment() (a /* in cm */, b int) { return 1, 2 } // want `results "a" and "b" share a type; write it after each name`

func commentInType() (a, b map[string] /* by name */ int) { return nil, nil } // want `results "a" and "b" share a type; write it after each name`

func several() (a, b struct { // want `results "a" and "b" share a type; write it after each name`
	x int
}) {
	return a, b
}

func ownLine() (
	width, height int, // want `results "width" and "height" share a type; write it after each name`
) {
	return 1, 2
}

type (
	bounds func() (low, high int) // want `results "low" and "high" share a type; write it after each name`

	sizer interface {
		size() (width, height int) // want `results "width" and "height" share a type; write it after each name`
	}
)

func nested(run func() (a, b int)) (c, d int) { // want `results "a" and "b" share a type; write it after each name` `results "c" and "d" share a type; write it after each name`
	return func() (a, b int) { return run() }() // want `results "a" and "b" share a type; write it after each name`
}
