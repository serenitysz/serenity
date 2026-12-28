package sample

import (
	"slices"
	"sort" // for the names
)

func comment(names []string) int {
	sort.Strings(names) // want `use slices.Sort instead of sort.Strings`
	return slices.Index(names, "a")
}
