package rules

import (
	"cmp"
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

// spot is where an issue is in its file, and in the list that is not sorted yet.
type spot struct {
	at   uint64 // the line and then the column
	id   uint16
	from uint32
}

// sorter has the memory that sorting takes, for the next list to use again.
type sorter struct {
	issues      []Issue
	order, room []spot
	runs        []int // where each run of spots in order ends
}

var sorters = sync.Pool{New: func() any { return new(sorter) }}

// SortByPosition sorts the issues of one file. They come as a few runs in order, those of the rules on the whole file
// and those of the walk down the file, so it merges these. An issue is large: only their spots move until the end.
func SortByPosition(issues []Issue) {
	s := sorters.Get().(*sorter)

	if s.start(issues); len(s.runs) > 1 {
		for len(s.runs) > 1 {
			s.mergePairs()
		}

		s.move(issues)
	}

	s.issues = nil // the next list can come much later
	sorters.Put(s)
}

// move puts each issue where its spot is now.
func (s *sorter) move(issues []Issue) {
	for i := range s.order {
		moved := issues[i]

		// Each place gets its issue from another one, up to the one that gets the first.
		for to := uint32(i); s.order[to].from != to; {
			from := s.order[to].from
			s.order[to].from = to

			if from == uint32(i) {
				issues[to] = moved
				break
			}

			issues[to], to = issues[from], from
		}
	}
}

// start finds the runs of a list.
func (s *sorter) start(issues []Issue) {
	const columnBits = 32

	s.issues, s.order, s.runs = issues, s.order[:0], s.runs[:0]

	for i := range issues {
		issue := &issues[i]
		here := spot{uint64(issue.Line)<<columnBits | uint64(issue.Column), issue.ID, uint32(i)}

		if i > 0 && s.isBefore(here, s.order[i-1]) {
			s.runs = append(s.runs, i)
		}

		s.order = append(s.order, here)
	}

	s.runs = append(s.runs, len(issues))
}

func (s *sorter) isBefore(a, b spot) bool {
	if a.at != b.at || a.id != b.id {
		return a.at < b.at || a.at == b.at && a.id < b.id
	}

	return ComparePosition(&s.issues[a.from], &s.issues[b.from]) < 0
}

// mergePairs merges each run with the next one.
func (s *sorter) mergePairs() {
	const pair = 2

	merged, ends, start := s.room[:0], s.runs[:0], 0

	for i := 0; i < len(s.runs); i += pair {
		middle, end := s.runs[i], s.runs[min(i+1, len(s.runs)-1)]
		a, b := s.order[start:middle], s.order[middle:end]

		for len(a) > 0 && len(b) > 0 {
			if s.isBefore(b[0], a[0]) {
				merged, b = append(merged, b[0]), b[1:]
			} else {
				merged, a = append(merged, a[0]), a[1:]
			}
		}

		merged = append(append(merged, a...), b...)
		ends = append(ends, end)
		start = end
	}

	s.order, s.room, s.runs = merged, s.order, ends
}
