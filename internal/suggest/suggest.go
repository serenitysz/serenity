// Package suggest finds the name that a misspelled one stands for.
package suggest

import "strings"

const (
	// lettersPerTypo is how much of a name must be right: one mistake in every three letters.
	lettersPerTypo = 3
	// minPrefix is how long a name must be to stand for a longer one that starts with it.
	minPrefix = 3
)

// Closest returns the candidate that name most likely stands for, or "" when none is close.
// Letter case, dashes and underscores do not count, so noMagicNumbers is no-magic-numbers.
func Closest(name string, candidates []string) string {
	best, bestDistance := "", -1

	for _, candidate := range candidates {
		if d := Distance(name, candidate); d >= 0 && (bestDistance < 0 || d < bestDistance) {
			best, bestDistance = candidate, d
		}
	}

	return best
}

// Hint is the hint for a value that is none of those that there are.
func Hint(value string, values ...string) string {
	use := "use " + strings.Join(values[:len(values)-1], ", ") + " or " + values[len(values)-1]

	if closest := Closest(value, values); closest != "" {
		return "did you mean " + closest + "? " + use
	}

	return use
}

// Distance returns how many typos name is away from candidate, or -1 when they are too
// different for one to stand for the other. 0 means they are the same but for their style.
func Distance(name, candidate string) int {
	a, b := normalize(name), normalize(candidate)
	if a == b {
		return 0
	}

	if a == "" || b == "" {
		return -1
	}

	d := edits(a, b)
	if d <= max(1, min(len(a), len(b))/lettersPerTypo) {
		return d
	}

	// warning stands for warn, and maxLine for maxLineLength.
	if min(len(a), len(b)) >= minPrefix && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a)) {
		return d
	}

	return -1
}

var separators = strings.NewReplacer("-", "", "_", "")

func normalize(name string) string { return strings.ToLower(separators.Replace(name)) }

// edits is the number of letters to add, remove, replace or swap with the next one to turn a
// into b.
func edits(a, b string) int {
	// Rows of the usual table: row[j] is the edits from a[:i] to b[:j].
	beforeLast := make([]int, len(b)+1)
	last := make([]int, len(b)+1)
	row := make([]int, len(b)+1)

	for j := range last {
		last[j] = j
	}

	for i := range len(a) {
		row[0] = i + 1

		for j := range len(b) {
			replace := last[j]
			if a[i] != b[j] {
				replace++
			}

			row[j+1] = min(last[j+1]+1, row[j]+1, replace)

			if i > 0 && j > 0 && a[i] == b[j-1] && a[i-1] == b[j] {
				row[j+1] = min(row[j+1], beforeLast[j-1]+1)
			}
		}

		beforeLast, last, row = last, row, beforeLast
	}

	return last[len(b)]
}
