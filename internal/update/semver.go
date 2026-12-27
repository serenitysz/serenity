package update

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
)

// semver is a semantic version. Its build metadata, which does not order versions, is left out.
type semver struct {
	major, minor, patch uint64

	pre string // such as rc.1, "" for a release
}

// parseVersion reads a version such as 0.3.1 or v0.4.0-rc.1.
func parseVersion(s string) (v semver, ok bool) {
	s, _, _ = strings.Cut(strings.TrimPrefix(s, "v"), "+")
	core, pre, hasPre := strings.Cut(s, "-")

	major, rest, _ := strings.Cut(core, ".")
	minor, patch, _ := strings.Cut(rest, ".")

	v.pre = pre
	ok = !hasPre || isPrerelease(pre)

	for _, part := range []struct {
		text string
		to   *uint64
	}{{major, &v.major}, {minor, &v.minor}, {patch, &v.patch}} {
		n, err := strconv.ParseUint(part.text, 10, 64)
		*part.to, ok = n, ok && err == nil
	}

	return v, ok
}

// isPrerelease reports whether s has only what a version, and so a URL made of it, may have.
func isPrerelease(s string) bool {
	return s != "" && strings.Trim(s, "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ-.") == ""
}

func (v semver) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch)
	if v.pre != "" {
		s += "-" + v.pre
	}

	return s
}

func (v semver) compare(w semver) int {
	c := cmp.Or(cmp.Compare(v.major, w.major), cmp.Compare(v.minor, w.minor), cmp.Compare(v.patch, w.patch))

	switch {
	case c != 0:
		return c
	case v.pre == w.pre:
		return 0
	case v.pre == "":
		return 1 // a release comes after its prereleases
	case w.pre == "":
		return -1
	}

	return comparePrereleases(strings.Split(v.pre, "."), strings.Split(w.pre, "."))
}

func comparePrereleases(a, b []string) int {
	for i := range min(len(a), len(b)) {
		m, errM := strconv.ParseUint(a[i], 10, 64)
		n, errN := strconv.ParseUint(b[i], 10, 64)

		c := strings.Compare(a[i], b[i])

		switch {
		case errM == nil && errN == nil:
			c = cmp.Compare(m, n)
		case errM == nil:
			c = -1 // numbers come before words
		case errN == nil:
			c = 1
		}

		if c != 0 {
			return c
		}
	}

	return cmp.Compare(len(a), len(b))
}
