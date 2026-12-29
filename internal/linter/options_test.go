package linter

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// found returns the lines of the issues in src with a rule set like that, and their messages.
func found(t *testing.T, name string, set rules.RuleConfig, src string) (lines []uint32, messages []string) {
	t.Helper()

	issues, _ := lintSources(t, map[string]string{"a.go": src}, newConfig(rules.RuleSet{name: &set}, false), Options{})

	for _, issue := range issues {
		if issue.ID != rules.ParseErrorID && rules.GetRuleName(issue.ID) != name {
			continue
		}

		lines = append(lines, issue.Line)
		messages = append(messages, rules.FormatMessage(issue))
	}

	return lines, messages
}

func TestNoRestrictedImports_PackagesBelow(t *testing.T) {
	const src = `package p

import (
	"io/ioutil"
	"log"
	"log/slog"
	"logger"

	"github.com/a/b"
	"github.com/a/b/c/d"
	"github.com/a/bc"
	"github.com/a"
	x "github.com/a/z"
)
`

	for _, tt := range []struct {
		packages rules.Imports
		want     []uint32
	}{
		{rules.Imports{"log": ""}, []uint32{5}},
		{rules.Imports{"log/...": ""}, []uint32{5, 6}},
		{rules.Imports{"github.com/a/b/...": ""}, []uint32{9, 10}},
		{rules.Imports{"github.com/a/...": ""}, []uint32{9, 10, 11, 12, 13}},
		{rules.Imports{"github.com/...": "", "io": ""}, []uint32{9, 10, 11, 12, 13}},
		{rules.Imports{"io/...": "", "github.com/a/b/c": ""}, []uint32{4}},
		{rules.Imports{"git/...": "", "b/...": "", "github.com/a/b/c/d/e/...": ""}, nil},
	} {
		if got, _ := found(t, "no-restricted-imports", rules.RuleConfig{Packages: tt.packages}, src); !slices.Equal(got, tt.want) {
			t.Errorf("%v: got the lines %v, want %v", tt.packages, got, tt.want)
		}
	}
}

// The message that counts is that of the package itself, or of the closest one above it.
func TestNoRestrictedImports_Messages(t *testing.T) {
	_, got := found(t, "no-restricted-imports", rules.RuleConfig{Packages: rules.Imports{
		"a": "", "a/...": "above", "a/b/...": "use\n\tc  instead", "a/b/d": "itself", "a/b/e": "",
	}}, `package p

import (
	"a"
	"a/z"
	"a/b"
	"a/b/c"
	"a/b/d"
	"a/b/e"
)
`)

	want := []string{
		`package "a" is disallowed by configuration`,
		`package "a/z" is not allowed: above`,
		`package "a/b" is not allowed: use c instead`,
		`package "a/b/c" is not allowed: use c instead`,
		`package "a/b/d" is not allowed: itself`,
		`package "a/b/e" is disallowed by configuration`,
	}

	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The lines are those of the closest function, which can be a literal.
func TestNoBareReturns_Max(t *testing.T) {
	const src = `package p

func one() (n int) { return }

func three() (n int) {
	return
}

func long() (n int) {
	f := func() (n int) {
		return
	}

	g := func() (n int) {
		n = f()

		n++

		return
	}

	return g()
}

func last() (n int) {
	func() { return }()

	n = 2

	return
}
`

	for limit, want := range map[uint16][]uint32{0: {3, 6, 11, 19, 30}, 1: {6, 11, 19, 30}, 3: {19, 30}, 6: {19, 30}, 7: nil, 30: nil} {
		set := rules.RuleConfig{}
		if limit > 0 {
			set.Max = &limit
		}

		if got, _ := found(t, "no-bare-returns", set, src); !slices.Equal(got, want) {
			t.Errorf("max %d: got the lines %v, want %v", limit, got, want)
		}
	}
}

// A number is allowed in every spelling.
func TestNoMagicNumbers_Allow(t *testing.T) {
	values := []string{"24", "0x18", "0b11000", "2_4", "24.0", "2.4e1", "0.5", ".5", "5e-1", "25", "-24", "24i", "'a'", "0", "1.0"}

	var src strings.Builder

	src.WriteString("package p\n\n")

	for i, value := range values {
		fmt.Fprintf(&src, "var v%d = %s\n", i, value)
	}

	for _, tt := range []struct {
		allow []any
		want  []uint32
	}{
		{nil, []uint32{3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}},
		{[]any{24.0}, []uint32{9, 10, 11, 12}},
		{[]any{0.5, 25.0, 3.0}, []uint32{3, 4, 5, 6, 7, 8, 13}},
	} {
		if got, _ := found(t, "no-magic-numbers", rules.RuleConfig{Allow: tt.allow}, src.String()); !slices.Equal(got, tt.want) {
			t.Errorf("allow %v: got the lines %v, want %v", tt.allow, got, tt.want)
		}
	}
}

func TestNoUnusedParams_Allow(t *testing.T) {
	const src = "package p\n\nfunc f(_n, ctx,\n\tmax_ int) {}\n"

	for _, tt := range []struct {
		allow []any
		want  []uint32
	}{
		{nil, []uint32{3, 3, 4}},
		{[]any{"^_"}, []uint32{3, 4}},
		{[]any{"^ctx$", "_"}, nil},
	} {
		if got, _ := found(t, "no-unused-params", rules.RuleConfig{Allow: tt.allow}, src); !slices.Equal(got, tt.want) {
			t.Errorf("allow %v: got the lines %v, want %v", tt.allow, got, tt.want)
		}
	}
}

// A name is allowed as it is, and not the ones that have it in them.
func TestNoBuiltinShadowing_Allow(t *testing.T) {
	const src = "package p\n\nfunc f(max, min int) {\n\tmaxes, len, copy := max, min, 0\n\t_, _, _ = maxes, len, copy\n}\n"

	for _, tt := range []struct {
		allow []any
		want  []uint32
	}{
		{nil, []uint32{3, 3, 4, 4}},
		{[]any{"max", "len"}, []uint32{3, 4}},
		{[]any{"ma", "max|min", ".*"}, []uint32{3, 3, 4, 4}},
	} {
		if got, _ := found(t, "no-builtin-shadowing", rules.RuleConfig{Allow: tt.allow}, src); !slices.Equal(got, tt.want) {
			t.Errorf("allow %v: got the lines %v, want %v", tt.allow, got, tt.want)
		}
	}
}

// With keepScope, an else that keeps its names, or those of its if, from the code after it can stay.
func TestNoSuperfluousElse_KeepScope(t *testing.T) {
	const src = `package p

func f(a, b bool) int {
	if a {
		return 1
	} else {
		println(b)
	}

	if a {
		return 1
	} else {
		n := 2
		println(n)
	}

	if c := a && b; c {
		return 1
	} else {
		println(b)
	}

	if a {
		return 1
	} else {
		n := 2
		return n
	}
}
`

	for keep, want := range map[bool][]uint32{false: {6, 12, 19, 25}, true: {6, 25}} {
		if got, _ := found(t, "no-superfluous-else", rules.RuleConfig{KeepScope: &keep}, src); !slices.Equal(got, want) {
			t.Errorf("keepScope %t: got the lines %v, want %v", keep, got, want)
		}
	}
}

// Only the default of a switch can do the same as a case, and not two cases.
func TestNoIdenticalBranches_Allow(t *testing.T) {
	const src = `package p

func f(n int) int {
	switch n {
	case 1:
		return 1
	case 2:
		return 2
	case 3:
		return 2
	default:
		return 1
	}
}

func g(n int) int {
	switch n {
	default:
		return n
	case 1:
		return n
	}
}

func h(ok bool) int {
	if ok {
		return 1
	} else {
		return 1
	}
}
`

	for _, tt := range []struct {
		allow []any
		want  []uint32
	}{
		{nil, []uint32{9, 11, 20, 26}},
		{[]any{}, []uint32{9, 11, 20, 26}},
		{[]any{"default"}, []uint32{9, 26}},
	} {
		if got, _ := found(t, "no-identical-branches", rules.RuleConfig{Allow: tt.allow}, src); !slices.Equal(got, tt.want) {
			t.Errorf("allow %v: got the lines %v, want %v", tt.allow, got, tt.want)
		}
	}
}

func TestNoUncheckedTypeAssertions_Allow(t *testing.T) {
	const src = `package p

func f(v any) {
	a := v.(int)
	b, _ := v.(int)
	var c, _ = v.(int)
	d, ok := v.(int)
	println(a, b, c, d, ok)
}
`

	for _, tt := range []struct {
		allow []any
		want  []uint32
	}{
		{nil, []uint32{4, 5, 6}},
		{[]any{"_"}, []uint32{4}},
	} {
		if got, _ := found(t, "no-unchecked-type-assertions", rules.RuleConfig{Allow: tt.allow}, src); !slices.Equal(got, tt.want) {
			t.Errorf("allow %v: got the lines %v, want %v", tt.allow, got, tt.want)
		}
	}
}

// A key is left alone as a whole, and an option only for its key.
func TestNoInvalidStructTags_Allow(t *testing.T) {
	const src = "package p\n\ntype T struct {\n" +
		"\tA int `json:\"a,inlined\"`\n" +
		"\tB int `xml:\"b,inlined\"`\n" +
		"\tC int `json:\"c,strin\"`\n" +
		"\tD int `json:\"a\"`\n" +
		"\tE int `json:\"e\" json:\"e\"`\n" +
		"\tF int `json:\"f\"xml`\n" +
		"}\n"

	for _, tt := range []struct {
		allow []any
		want  []uint32
	}{
		{nil, []uint32{4, 5, 6, 7, 8, 9}},
		{[]any{"json:inlined"}, []uint32{5, 6, 7, 8, 9}},
		{[]any{"json:inlined", "xml:inlined", "json:strin"}, []uint32{7, 8, 9}},
		{[]any{"json"}, []uint32{5, 9}},
		{[]any{"inlined", "json:", ":inlined", "db", "db:x"}, []uint32{4, 5, 6, 7, 8, 9}},
	} {
		if got, _ := found(t, "no-invalid-struct-tags", rules.RuleConfig{Allow: tt.allow}, src); !slices.Equal(got, tt.want) {
			t.Errorf("allow %v: got the lines %v, want %v", tt.allow, got, tt.want)
		}
	}
}

// The function that counts is the one of the file, also for a call in a literal inside of it.
func TestNoDeepExit_Allow(t *testing.T) {
	const src = `package p

import "os"

func fatal() { os.Exit(1) }

func fatalf() {
	func() { os.Exit(1) }()
}

type cmd struct{}

func (cmd) usage() { os.Exit(2) }

func isFatal() { os.Exit(1) }
`

	for _, tt := range []struct {
		allow []any
		want  []uint32
	}{
		{nil, []uint32{5, 8, 13, 15}},
		{[]any{"^fatal"}, []uint32{13, 15}},
		{[]any{"^fatal$", "^usage$"}, []uint32{8, 15}},
		{[]any{"(?i)fatal", "usage"}, nil},
	} {
		if got, _ := found(t, "no-deep-exit", rules.RuleConfig{Allow: tt.allow}, src); !slices.Equal(got, tt.want) {
			t.Errorf("allow %v: got the lines %v, want %v", tt.allow, got, tt.want)
		}
	}
}

// A pattern is about the whole address, as the code has it.
func TestNoInsecureURLs_Allow(t *testing.T) {
	const src = "package p\n\nconst (\n" +
		"\ta = \"http://deb.debian.org/debian\"\n" +
		"\tb = `http://deb.debian.org.acme.com/`\n" +
		"\tc = \"ws://acme.com/http://deb.debian.org/\"\n" +
		")\n"

	for _, tt := range []struct {
		allow []any
		want  []uint32
	}{
		{nil, []uint32{4, 5, 6}},
		{[]any{`^http://deb\.debian\.org/`}, []uint32{5, 6}},
		{[]any{`deb\.debian\.org`}, nil},
		{[]any{`^ws:`, `acme\.com/$`}, []uint32{4}},
	} {
		if got, _ := found(t, "no-insecure-urls", rules.RuleConfig{Allow: tt.allow}, src); !slices.Equal(got, tt.want) {
			t.Errorf("allow %v: got the lines %v, want %v", tt.allow, got, tt.want)
		}
	}
}
