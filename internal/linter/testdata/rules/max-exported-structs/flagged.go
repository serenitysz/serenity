// Package sample has more structs than a file should.
package sample // want `file has 6 exported structs; limit is 5`

import "time"

// The fields of a struct can be other ones.
type (
	First struct {
		Inner struct{ Name string }
	}

	Second struct{}
	third  struct{}
)

type Third[K comparable, V any] struct {
	Items map[K]V
}

type Fourth = struct{ Name string }

type Fifth (struct{ time.Time })

type Écart struct{}
