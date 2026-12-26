package sample

type stats struct{ hits int }

func count(s *stats, items []int) int {
	total := 0
	total += 1 // want `use ++ or -- instead of += 1 or -= 1 for "total" in function "count"`

	for i := len(items); i > 0; i -= 1 { // want `use ++ or -- instead of += 1 or -= 1 for "i" in function "count"`
		s.hits += 1 // want `use ++ or -- instead of += 1 or -= 1 for "s.hits" in function "count"`
	}

	switch total -= 1; total { // want `use ++ or -- instead of += 1 or -= 1 for "total" in function "count"`
	case 0:
		total += 1 // the fix keeps this comment // want `use ++ or -- instead of += 1 or -= 1 for "total" in function "count"`
	}

	return total
}
