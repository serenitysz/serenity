package rules

import (
	"math/rand"
	"slices"
	"testing"
)

func TestSortByPosition(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	byPosition := func(a, b Issue) int { return ComparePosition(&a, &b) } // it leaves out EndColumn, and so what is equal has to stay in order

	// The rules leave a few runs in order: one of those about the file, and others from the walk.
	for runs := 1; runs <= 6; runs++ {
		for range 500 {
			var issues []Issue

			for range runs {
				run := make([]Issue, rng.Intn(1+rng.Intn(60)))
				for i := range run {
					run[i] = Issue{Line: uint32(rng.Intn(5)), Column: uint32(rng.Intn(3)), ID: uint16(rng.Intn(3)), EndColumn: rng.Uint32()}
				}

				slices.SortFunc(run, byPosition)
				issues = append(issues, run...)
			}

			want := slices.Clone(issues)
			slices.SortStableFunc(want, byPosition)

			SortByPosition(issues)

			if !slices.Equal(issues, want) {
				t.Fatalf("got %+v, want %+v", issues, want)
			}
		}
	}
}
