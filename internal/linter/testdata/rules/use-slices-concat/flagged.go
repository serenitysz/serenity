package sample

import "strings"

type rule struct {
	name string
	args []string
}

type group struct {
	rules []*rule
	more  []*rule
	sum   [32]byte
}

func nested(a, b []string, g *group, extra ...string) {
	_ = append(append([]string{}, a...), b...)                                   // want `use slices.Concat instead of 2 appends`
	_ = append(append([]string(nil), a...), extra...)                            // want `use slices.Concat instead of 2 appends`
	_ = append(append(([]string)(nil), a...), b...)                              // want `use slices.Concat instead of 2 appends`
	_ = append(append(append([]*rule{}, g.rules...), g.more...), g.rules[1:]...) // want `use slices.Concat instead of 3 appends`
	_ = append(append(make([]string, 0), a...), b...)                            // want `use slices.Concat instead of 2 appends`
	_ = append(append(make([]string, 0, len(a)+len(b)), a...), b...)             // want `use slices.Concat instead of 2 appends`
	// want `use slices.Concat instead of 2 appends`
	_ = append(append(make([]string, 0,
		len(a[:1])+len(b)), a[:1]...), b...)
	_ = append(append([]string{}, load()...), b...)                 // want `use slices.Concat instead of 2 appends`
	_ = append(append([]string{}, a[:1]...), []string{"x", "y"}...) // want `use slices.Concat instead of 2 appends`
	_ = append(append([]string{}, a...), strings.Fields("x y")...)  // want `use slices.Concat instead of 2 appends`
	_ = append(append([]rule{}, all...), all...)                    // want `use slices.Concat instead of 2 appends`

	use(append(append([]string{}, append(append([]string(nil), a...), b...)...), a...)) // want `use slices.Concat instead of 2 appends` `use slices.Concat instead of 2 appends`
}

func bytesOf(prefix, message []byte, g *group) []byte {
	_ = append(append([]byte{}, prefix...), []byte("end")...)   // want `use slices.Concat instead of 2 appends`
	_ = append(append([]byte(nil), prefix[1:]...), g.sum[:]...) // want `use slices.Concat instead of 2 appends`

	return append(append([]byte{}, prefix...), message...) // want `use slices.Concat instead of 2 appends`
}

func lines(a, b []string) []string {
	// want `use slices.Concat instead of 2 appends`
	all := append([]string{}, a...)
	all = append(all, b...)

	// want `use slices.Concat instead of 3 appends`
	var both []string
	both = append(both, a...)
	both = append(both, b...)
	both = append(both, a[1:]...)

	// want `use slices.Concat instead of 2 appends`
	names := make([]string, 0, len(a)+len(b))
	names = append(names, a...)
	names = append(names, b...)

	// want `use slices.Concat instead of 2 appends`
	empty := []string{}
	empty = append(empty, all...)
	empty = append(empty, both...)
	for _, name := range names {
		empty = append(empty, name)
	}

	return empty
}

func blocks(a, b []string, kind int, done chan bool) {
	switch kind {
	case 1:
		// want `use slices.Concat instead of 2 appends`
		all := append([]string(nil), a...)
		all = append(all, b...)
		use(all)
	}

	select {
	case <-done:
		// want `use slices.Concat instead of 2 appends`
		all := append([]string(nil), a...)
		all = append(all, b...)
		use(all)
	default:
	}

	a = nil
	{
		// want `use slices.Concat instead of 2 appends`
		a := append([]string(nil), a...)
		a = append(a, b...)
		use(a)
	}
}

func comments(a, b []string) []string {
	// want `use slices.Concat instead of 2 appends`
	all := append([]string(nil), a...)
	// The others come last.
	all = append(all, b...)

	return all
}

func named(a args, b []string) []string {
	return append(append([]string(nil), a...), b...) // want `use slices.Concat instead of 2 appends`
}

func hidden(a, b []string, slices int) []string {
	return append(append([]string(nil), a...), b...) // want `use slices.Concat instead of 2 appends`
}

func generic[T any](a, b []T) []T {
	return append(append([]T(nil), a...), b...) // want `use slices.Concat instead of 2 appends`
}

type args []string

var all []rule

func load() []string { return nil }
