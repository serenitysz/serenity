package sample

import (
	"slices"
	"sort"
)

type node struct{ rank int }

// A type that others can use, one that is not a slice, and one with a variable of it.

type ByRank []node

func (b ByRank) Len() int           { return len(b) }
func (b ByRank) Less(i, j int) bool { return b[i].rank < b[j].rank }
func (b ByRank) Swap(i, j int)      { b[i], b[j] = b[j], b[i] }

type pairs struct{ keys, values []int }

func (p pairs) Len() int           { return len(p.keys) }
func (p pairs) Less(i, j int) bool { return p.keys[i] < p.keys[j] }
func (p pairs) Swap(i, j int)      { p.keys[i], p.keys[j] = p.keys[j], p.keys[i] }

type heap []node

func (h heap) Len() int           { return len(h) }
func (h heap) Less(i, j int) bool { return h[i].rank < h[j].rank }
func (h heap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }

func fine(names []string, nodes []node, h heap, less func(i, j int) bool, p pairs) {
	slices.Sort(names)
	sort.Sort(ByRank(nodes))
	sort.Sort(p)
	sort.Sort(h)
	sort.Sort(sort.Reverse(h))
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	sort.Sort(newSorter(nodes))
	_ = sort.Search(len(names), func(i int) bool { return names[i] >= "a" })
	_ = sort.SearchStrings(names, "a")

	// The function is not here, or does more with the places than to look at the elements.
	sort.Slice(names, less)
	sort.Slice(nodes, func(i, j int) bool { return names[i] < names[j] })
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].rank < nodes[j].rank || i < j })
	sort.Slice(nodes[1:], func(i, j int) bool { return nodes[i+1].rank < nodes[j+1].rank })
	sort.Slice(nodes[1:], func(i, j int) bool { return nodes[i].rank < nodes[j].rank })
	sort.Slice(nodes, func(_, _ int) bool { return false })
	sort.Slice(nodes, func(int, int) bool { return false })
	sort.Slice(load(), func(i, j int) bool { return load()[i] < load()[j] })
}

func byInterface(all any, nodes []node) {
	sort.Slice(all, func(i, j int) bool { return nodes[i].rank < nodes[j].rank })
}

type sorter struct{}

func (sorter) Strings(names []string) {}

func shadowed(sort sorter, names []string) {
	sort.Strings(names)
}

func newSorter(nodes []node) sort.Interface { return heap(nodes) }

func load() []int { return nil }
