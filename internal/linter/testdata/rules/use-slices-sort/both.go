package sample

import (
	list "slices"
	order "sort"
	"strings"
)

func both(text string, ranks []int) []string {
	names := strings.Fields(text)
	order.Strings(names) // want `use slices.Sort instead of order.Strings`
	// want `use slices.Sort instead of order.Slice`
	order.Slice(ranks, func(i, j int) bool {
		return ranks[i] < ranks[j]
	})

	return list.Clip(names)
}
