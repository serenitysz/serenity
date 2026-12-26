package rules

import (
	"math/rand"
	"slices"
	"testing"
)

func TestSortByPosition(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	byPosition := func(a, b Issue) int { return ComparePosition(&a, &b) }

	// One, two and more runs in order, of every small length: each takes another path.
	for runs := 1; runs <= 3; runs++ {
		for range 500 {
			var issues []Issue

			for range runs {
				run := make([]Issue, rng.Intn(6))
				for i := range run {
					run[i] = Issue{Line: uint32(rng.Intn(5)), Column: uint32(rng.Intn(3)), ID: uint16(rng.Intn(3))}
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
