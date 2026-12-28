package sample

import (
	"context"
	"io"
)

type shape struct{}

func two(width int, height int) {} // want `parameters "width" and "height" have the same type; write it once, after the last name`

func three(x int, y int, z int) {} // want `parameters "x" and "z" have the same type; write it once, after the last name`

func grouped(x, y int, z int) {} // want `parameters "x" and "z" have the same type; write it once, after the last name`

func groupedLast(x int, y, z int) {} // want `parameters "x" and "z" have the same type; write it once, after the last name`

func twoGroups(ctx context.Context, first string, last string, x int, y int) {} // want `parameters "first" and "last" have the same type; write it once, after the last name` `parameters "x" and "y" have the same type; write it once, after the last name`

func inTheMiddle(ctx context.Context, first string, last string, rest ...string) {} // want `parameters "first" and "last" have the same type; write it once, after the last name`

func blank(_ int, _ int) {} // want `parameters "_" and "_" have the same type; write it once, after the last name`

func pointers(a *shape, b *shape) {} // want `parameters "a" and "b" have the same type; write it once, after the last name`

func functions(before func(int) error, after func(int) error) {} // want `parameters "before" and "after" have the same type; write it once, after the last name`

func literals(a struct{ x int }, b struct{ x int }) {} // want `parameters "a" and "b" have the same type; write it once, after the last name`

func foreign(in io.Reader, other io.Reader) {} // want `parameters "in" and "other" have the same type; write it once, after the last name`

func spacesDiffer(a map[string]func(a, b int), b map[string]func(a, b int)) {} // want `parameters "a" and "b" have the same type; write it once, after the last name`

func (shape) method(a int, b int) {} // want `parameters "a" and "b" have the same type; write it once, after the last name`

func generic[T any](a []T, b []T) {} // want `parameters "a" and "b" have the same type; write it once, after the last name`

func число(ширина int, высота int) {} // want `parameters "ширина" and "высота" have the same type; write it once, after the last name`

func noBody(a int, b int) // want `parameters "a" and "b" have the same type; write it once, after the last name`

func comment(a int /* in cm */, b int) {} // want `parameters "a" and "b" have the same type; write it once, after the last name`

func commentAfterName(a /* in cm */ int, b int) {} // want `parameters "a" and "b" have the same type; write it once, after the last name`

func commentAfter(a int, b int /* in cm */) {} // want `parameters "a" and "b" have the same type; write it once, after the last name`

func ownLine(
	ctx context.Context,
	width int, height int, // want `parameters "width" and "height" have the same type; write it once, after the last name`
) {
}

func returned(a int, b int) (c int, d int) { return a, b } // want `parameters "a" and "b" have the same type; write it once, after the last name`

// Each function type has parameters of its own.
type (
	compare func(a int, b int) int // want `parameters "a" and "b" have the same type; write it once, after the last name`

	walker interface {
		visit(name string, path string) error // want `parameters "name" and "path" have the same type; write it once, after the last name`
	}

	handler struct {
		run func(in string, out string) // want `parameters "in" and "out" have the same type; write it once, after the last name`
	}
)

func nested(run func(a int, b int), a int, b int) { // want `parameters "a" and "b" have the same type; write it once, after the last name` `parameters "a" and "b" have the same type; write it once, after the last name`
	sum := func(a int, b int) int { return a + b } // want `parameters "a" and "b" have the same type; write it once, after the last name`

	var minus func(a int, b int) int // want `parameters "a" and "b" have the same type; write it once, after the last name`

	_, _ = sum, minus
}
