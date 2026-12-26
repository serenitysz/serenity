package rules

import (
	"cmp"
	"slices"
	"strings"
)

// ComparePosition orders issues of one file: line, column, rule id, then every other field
// so the order is total and never depends on worker timing.
func ComparePosition(a, b *Issue) int {
	if c := cmp.Compare(a.Line, b.Line); c != 0 {
		return c
	}

	if c := cmp.Compare(a.Column, b.Column); c != 0 {
		return c
	}

	if c := cmp.Compare(a.ID, b.ID); c != 0 {
		return c
	}

	if c := cmp.Compare(a.Severity, b.Severity); c != 0 {
		return c
	}

	if c := strings.Compare(a.ArgStr1, b.ArgStr1); c != 0 {
		return c
	}

	if c := cmp.Compare(a.ArgInt1, b.ArgInt1); c != 0 {
		return c
	}

	if c := cmp.Compare(a.ArgInt2, b.ArgInt2); c != 0 {
		return c
	}

	return cmp.Compare(a.Flags, b.Flags)
}

// SortByPosition sorts the issues of one file. Issues already in order cost one pass.
func SortByPosition(issues []Issue) {
	for i := 1; i < len(issues); i++ {
		if ComparePosition(&issues[i-1], &issues[i]) > 0 {
			slices.SortFunc(issues, func(a, b Issue) int { return ComparePosition(&a, &b) })
			return
		}
	}
}
