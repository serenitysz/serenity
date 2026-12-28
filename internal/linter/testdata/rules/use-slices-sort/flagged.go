package sample

import (
	"fmt"
	"sort"
	"strings"
)

type item struct {
	name string
	rank int
}

type store struct {
	names []string
	items []item
	byKey map[string][]int
}

type byRank []item

func (b byRank) Len() int           { return len(b) }
func (b byRank) Less(i, j int) bool { return b[i].rank < b[j].rank }
func (b byRank) Swap(i, j int)      { b[i], b[j] = b[j], b[i] }

func simple(s *store, ranks []int, sizes []float64) bool {
	sort.Strings(s.names)      // want `use slices.Sort instead of sort.Strings`
	sort.Ints(ranks)           // want `use slices.Sort instead of sort.Ints`
	sort.Float64s(sizes)       // want `use slices.Sort instead of sort.Float64s`
	sort.Ints(s.byKey["a"])    // want `use slices.Sort instead of sort.Ints`
	sort.Strings(s.names[1:3]) // want `use slices.Sort instead of sort.Strings`
	sort.Strings(              // want `use slices.Sort instead of sort.Strings`
		// The first ones are sorted already.
		s.names[1:],
	)
	defer sort.Strings(s.names) // want `use slices.Sort instead of sort.Strings`

	return sort.StringsAreSorted(s.names) && sort.IntsAreSorted(ranks) && // want `use slices.IsSorted instead of sort.StringsAreSorted` `use slices.IsSorted instead of sort.IntsAreSorted`
		sort.Float64sAreSorted(sizes) // want `use slices.IsSorted instead of sort.Float64sAreSorted`
}

func natural(s *store, ranks []int) bool {
	sort.Slice(ranks, func(i, j int) bool { return ranks[i] < ranks[j] }) // want `use slices.Sort instead of sort.Slice`
	// want `use slices.Sort instead of sort.Slice`
	sort.Slice(s.names, func(a int, b int) bool {
		return s.names[a] < s.names[b]
	})
	sort.SliceStable(ranks, func(i, j int) bool { return (ranks[i] < ranks[j]) })              // want `use slices.Sort instead of sort.SliceStable`
	sort.Slice(s.byKey["a"], func(i, j int) bool { return s.byKey["a"][i] < s.byKey["a"][j] }) // want `use slices.Sort instead of sort.Slice`
	sort.Slice(ranks, func(i, j int) bool {                                                    // want `use slices.Sort instead of sort.Slice`
		// The smallest one first.
		return ranks[i] < ranks[j]
	})

	return sort.SliceIsSorted(ranks, func(i, j int) bool { return ranks[i] < ranks[j] }) // want `use slices.IsSorted instead of sort.SliceIsSorted`
}

func ordered(s *store, ranks []int, weights map[int]int) bool {
	sort.Slice(ranks, func(i, j int) bool { return ranks[i] > ranks[j] })                   // want `use slices.SortFunc instead of sort.Slice`
	sort.Slice(ranks, func(i, j int) bool { return ranks[j] < ranks[i] })                   // want `use slices.SortFunc instead of sort.Slice`
	sort.Slice(ranks, func(i, j int) bool { return -ranks[i] < -ranks[j] })                 // want `use slices.SortFunc instead of sort.Slice`
	sort.Slice(ranks, func(i, j int) bool { return weights[ranks[i]] < weights[ranks[j]] }) // want `use slices.SortFunc instead of sort.Slice`
	sort.Slice(s.items, func(i, j int) bool { return s.items[i].name < s.items[j].name })   // want `use slices.SortFunc instead of sort.Slice`
	sort.SliceStable(s.items, func(i, j int) bool {                                         // want `use slices.SortStableFunc instead of sort.SliceStable`
		a, b := s.items[i], s.items[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}

		return strings.Compare(a.name, b.name) < 0
	})

	return sort.SliceIsSorted(s.items, func(i, j int) bool { return s.items[i].rank < s.items[j].rank }) // want `use slices.IsSortedFunc instead of sort.SliceIsSorted`
}

func basic(names []string, ranks []int) bool {
	sort.Sort(sort.StringSlice(names))    // want `use slices.Sort instead of sort.Sort`
	sort.Stable(sort.IntSlice(ranks[1:])) // want `use slices.Sort instead of sort.Stable`

	return sort.IsSorted(sort.Float64Slice{1, 2}) || sort.IsSorted(sort.IntSlice(ranks)) // want `use slices.IsSorted instead of sort.IsSorted`
}

func sorters(items []item) bool {
	sort.Sort(byRank(items))   // want `use slices.SortFunc instead of sort.Sort`
	sort.Stable(byRank(items)) // want `use slices.SortStableFunc instead of sort.Stable`

	return sort.IsSorted(byRank(items)) // want `use slices.IsSortedFunc instead of sort.IsSorted`
}

func hidden(ranks []int) {
	slices := fmt.Sprint(ranks)
	sort.Ints(ranks) // want `use slices.Sort instead of sort.Ints`
	_ = slices
}
