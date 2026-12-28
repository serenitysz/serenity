package sample

import list "slices"

func renamed(a, b []int) []int {
	// want `use slices.Concat instead of 2 appends`
	var all []int
	all = append(all, a...)
	all = append(all, b...)
	list.Sort(all)

	return all
}
