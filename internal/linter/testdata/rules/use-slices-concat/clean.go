package sample

import (
	"slices"
	"strings"
)

type box struct {
	names []string
	text  string
}

func fine(a, b []string, bx *box) {
	_ = slices.Concat(a, b)
	_ = append([]string{}, a...)
	_ = append(a, b...)
	_ = append(append(a, b...), a...)
	_ = append(append([]string{}, a...), "x")
	_ = append(append([]string{}, "x"), a...)
	_ = append(append([]string{"x"}, a...), b...)
	_ = append(append(a[:0:0], a...), b...)
	_ = append(append(a[:len(a):len(a)], a...), b...)
	_ = append(append(make([]string, 1), a...), b...)
	_ = append(append(make([]string, 0, 10), a...), b...)
	_ = append(append(make([]string, 0, len(a)), a...), b...)
	_ = append(append(make([]string, 0, len(a)+len(b)+1), a...), b...)
	_ = append(append(make([]string, 0, len(b)+len(a)), a...), b...)
	_ = append(append(names{}, a...), b...)
	_ = append(append(names(nil), a...), b...)
	_ = append(append(make(names, 0), a...), b...)
}

// change may write to the first slice after append has copied it.
func order(a []string, ch chan []string) {
	_ = append(append([]string{}, a...), change(a)...)
	_ = append(append([]string{}, a...), <-ch...)
	_ = append(append([]string{}, a...), func() []string { a[0] = ""; return a }()...)

	all := append([]string{}, a...)
	all = append(all, change(a)...)
	_ = all
}

// Text can be appended to bytes, but slices.Concat only takes slices.
func text(b []byte, s string, bx *box, more ...string) {
	_ = append(append([]byte{}, b...), "text"...)
	_ = append(append([]byte{}, b...), s...)
	_ = append(append([]byte{}, b...), s[1:]...)
	_ = append(append([]byte(nil), b...), bx.text...)
	_ = append(append([]uint8(nil), b...), more[0]...)
	_ = append(append([]byte(nil), b...), strings.ToUpper("x")...)
	_ = append(append([]byte(nil), b...), raw("x")...)
}

func statements(a, b []string, bx *box) {
	one := append([]string{}, a...)
	one = append(one, "x")

	apart := append([]string{}, a...)
	change(apart)
	apart = append(apart, b...)

	itself := append([]string{}, a...)
	itself = append(itself, itself...)

	var twice []string
	twice = append(twice, a...)
	twice = append(twice, twice...)

	var more []string
	more = append(more, a...)
	more = append(more, b...)
	more = append(more, "x")

	var other []string
	other = append(a, b...)
	other = append(other, b...)

	var single []string
	single = append(single, a...)

	full := []string{"x"}
	full = append(full, a...)
	full = append(full, b...)

	later := one
	later = append(later, a...)
	later = append(later, b...)

	bx.names = append([]string{}, a...)
	bx.names = append(bx.names, b...)

	x, y := []string{}, []string{}
	x = append(x, a...)
	x = append(x, b...)

	use(one, apart, itself, twice, more, other, single, full, later, x, y)
}

// Go takes a variable that only append uses, but not one that nothing uses.
func unused(a, b []string) {
	all := append([]string(nil), a...)
	all = append(all, b...)
}

func shadowed(a, b []string, append func(a []string, b ...string) []string) []string {
	return append(append([]string{}, a...), b...)
}

type (
	names []string
	raw   string
)

func change(a []string) []string { a[0] = ""; return a }

func use(...[]string) {}
