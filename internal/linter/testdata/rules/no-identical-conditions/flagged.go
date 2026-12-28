package sample

import "strings"

func grade(score int, name string) string {
	switch {
	case score > 90:
		return "A"
	case score > 80, score > 90: // want `line 7 asks the same, so this is never true here`
		return "B"
	case strings.HasPrefix(name, "a"):
		return "C"
	case strings.HasPrefix(name, "a"): // want `line 11 asks the same, so this is never true here`
		return "D"
	}

	if score > 70 {
		return "E"
	} else if score > 60 {
		return "F"
	} else if score > 70 { // want `line 17 asks the same, so this is never true here`
		return "G"
	}

	return ""
}

type list struct{ items []int }

func (l list) IsEmpty() bool { return len(l.items) == 0 }

func size(l list) int {
	if l.IsEmpty() {
		return 0
	} else if l.IsEmpty() { // want `line 33 asks the same, so this is never true here`
		return 1
	}

	return 2
}
