package update

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
)

// parseVersion returns a version such as v0.3.1 or 0.4.0-rc.1 without the v and its build metadata,
// which does not order versions. ok is false for anything else.
func parseVersion(s string) (v string, ok bool) {
	// Compiled here, since every command would pay for it at startup.
	parts := regexp.MustCompile(`^v?(\d+\.\d+\.\d+(-[\w.-]+)?)(\+.*)?$`).FindStringSubmatch(s)
	if parts == nil {
		return "", false
	}

	return parts[1], true
}

// compareVersions orders versions that parseVersion returns.
func compareVersions(a, b string) int {
	a, preA, isPreA := strings.Cut(a, "-")
	b, preB, isPreB := strings.Cut(b, "-")

	if c := compareParts(a, b); c != 0 {
		return c
	}

	if isPreA != isPreB { // a release comes after its prereleases
		if isPreA {
			return -1
		}

		return 1
	}

	return compareParts(preA, preB)
}

// compareParts compares what is between the dots: numbers by value, and before words.
func compareParts(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")

	for i := range min(len(x), len(y)) {
		m, errM := strconv.ParseUint(x[i], 10, 64)
		n, errN := strconv.ParseUint(y[i], 10, 64)

		c := strings.Compare(x[i], y[i])

		switch {
		case errM == nil && errN == nil:
			c = cmp.Compare(m, n)
		case errM == nil:
			c = -1
		case errN == nil:
			c = 1
		}

		if c != 0 {
			return c
		}
	}

	return cmp.Compare(len(x), len(y))
}
