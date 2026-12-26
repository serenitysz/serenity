package rules

import (
	"cmp"
	"slices"
	"strings"
	"sync"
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

// SortByPosition sorts the issues of one file. They come as a few runs that are in order: the
// rules on the whole file report first, and then the walk goes down the file.
func SortByPosition(issues []Issue) {
	split := sortedPrefix(issues)
	if split == len(issues) {
		return
	}

	if sortedPrefix(issues[split:]) == len(issues)-split {
		mergeRuns(issues, split)
		return
	}

	slices.SortFunc(issues, func(a, b Issue) int { return ComparePosition(&a, &b) })
}

// sortedPrefix returns how many issues from the first one on are in order.
func sortedPrefix(issues []Issue) int {
	for i := 1; i < len(issues); i++ {
		if ComparePosition(&issues[i-1], &issues[i]) > 0 {
			return i
		}
	}

	return len(issues)
}

// runs holds the copies mergeRuns makes.
var runs = sync.Pool{New: func() any { return new([]Issue) }}

// mergeRuns merges issues[:split] and issues[split:], both in order. Only the first is copied:
// the merge never writes past what it has read of the second.
func mergeRuns(issues []Issue, split int) {
	pooled := runs.Get().(*[]Issue)
	defer runs.Put(pooled)

	*pooled = append((*pooled)[:0], issues[:split]...)
	first, second := *pooled, issues[split:]

	for out := 0; len(first) > 0; out++ {
		if len(second) > 0 && ComparePosition(&second[0], &first[0]) < 0 {
			issues[out], second = second[0], second[1:]
			continue
		}

		issues[out], first = first[0], first[1:]
	}
}
