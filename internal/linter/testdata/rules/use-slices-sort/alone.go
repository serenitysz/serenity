package sample

import "sort"

func alone(names []string, ranks []int) {
	sort.Strings(names) // want `use slices.Sort instead of sort.Strings`
	sort.Ints(ranks)    // want `use slices.Sort instead of sort.Ints`
}
