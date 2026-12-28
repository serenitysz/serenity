package linter

import (
	"go/format"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// With keepScope, an else that keeps the names of its if from the code after it can stay.
func TestUseEarlyReturn_KeepScope(t *testing.T) {
	const src = `package p

func f(a, b bool) {
	if a {
		println(b)
	} else {
		return
	}

	if a {
		n := 2
		println(n)
	} else {
		return
	}

	if c := a && b; c {
		println(b)
	} else {
		return
	}

	if a {
		type t int
		println(t(1))
	} else {
		return
	}

	if a {
		for n := range 3 {
			println(n)
		}
	} else {
		return
	}

	if a {
		n := 2
		println(n)
	} else {
		return
	}
}
`

	for keep, want := range map[bool][]uint32{false: {4, 10, 17, 23, 30, 38}, true: {4, 30, 38}} {
		if got, _ := found(t, "use-early-return", rules.RuleConfig{KeepScope: &keep}, src); !slices.Equal(got, want) {
			t.Errorf("keepScope %t: got the lines %v, want %v", keep, got, want)
		}
	}
}

// The limit is about an if that has nothing after it, and nothing else.
func TestUseEarlyReturn_Max(t *testing.T) {
	const src = `package p

func f(list []int, a, b bool) {
	for _, n := range list {
		if n > 1 {
			println(1)
			println(2)
		}
	}

	func() {
		if a {
			println(1)

			// Two.
		}
	}()

	switch {
	case a:
		if b {
			println(1)
			println(2)
			println(3)
		}
	}

	for range 3 {
		if a {
			println(1)
			println(2)
			println(3)
		} else {
			println(4)
		}
	}

	{
		if a {
			println(1)
			println(2)
			println(3)
		}
	}

	if a {
		println(1)
	}
}

func g(a bool) {
	if a { println(1) }
}

func h(a bool) (n int) {
	if a {
		println(1)
		println(2)
	} else {
		return 1
	}

	if !a {
		println(1)
		return 2
	}

	return 3
}
`

	for limit, want := range map[uint16][]uint32{0: {56}, 1: {5, 12, 56}, 2: {12, 56}, 3: {56}, 100: {56}} {
		set := rules.RuleConfig{}
		if limit > 0 {
			set.Max = &limit
		}

		if got, _ := found(t, "use-early-return", set, src); !slices.Equal(got, want) {
			t.Errorf("max %d: got the lines %v, want %v", limit, got, want)
		}
	}
}

// These rules look at the same statements: each piece of code gets one advice, and a fix leads to no other.
func TestFlowRules_Neighbours(t *testing.T) {
	neighbours := warn(
		"no-bool-literal-compare", "no-empty-blocks", "no-identical-branches", "no-redundant-bool-if",
		"no-redundant-if-return", "no-single-case-switch", "no-superfluous-else", "no-unreachable-code",
		"no-unwrapped-errors", "no-useless-break", "no-useless-fallthrough", "no-useless-return",
		"use-cheap-operand-first", "use-default-last", "use-early-return", "use-switch-default",
	)

	reported := func(set rules.RuleSet, src map[string]string) (names []string) {
		issues, _ := lintSources(t, src, newConfig(set, false), Options{})
		for _, issue := range issues {
			names = append(names, rules.GetRuleName(issue.ID))
		}

		slices.Sort(names)

		return names
	}

	for name, tt := range map[string]struct {
		body string
		want []string
		// off is a rule to turn off, and without the ones that speak then.
		off     string
		without []string
	}{
		"the if ends": {
			body: "if a { return 1 } else { println() }",
			want: []string{"no-superfluous-else"}, off: "no-superfluous-else",
		},
		"the else ends": {
			body: "if a { println() } else { return 1 }",
			want: []string{"use-early-return"}, off: "use-early-return",
		},
		"both end": {
			body: "_ = func() int { if a { return 1 } else { return 2 } }",
			want: []string{"no-superfluous-else"}, off: "no-superfluous-else",
		},
		"an else inside each other": {
			body: "if a { if b { println() } else { return 1 } } else { println(1) }",
			want: []string{"use-early-return"},
		},
		"both ends of a chain": {
			body: "if a { return 1 } else if b { println() } else { return 2 }",
			want: []string{"use-early-return"},
		},
		"an empty if": {
			body: "if a { } else { return 1 }",
			want: []string{"no-empty-blocks"}, off: "no-empty-blocks",
		},
		"the same in both": {
			body: "if a { println(n); n++ } else { println(n); n++ }",
			want: []string{"no-identical-branches"}, off: "no-identical-branches",
		},
		"both bools": {
			body: "_ = func() bool { if a { return true } else { return false } }",
			want: []string{"no-redundant-bool-if"},
			off:  "no-redundant-bool-if", without: []string{"no-superfluous-else"},
		},
		"bools with more in them": {
			body: "_ = func() bool { if a { println(); return true } else { return false } }",
			want: []string{"no-superfluous-else"},
		},
		"a bool compared with true": {
			body: "_ = func() bool { if a == true { return true }; return false }",
			want: []string{"no-bool-literal-compare", "no-redundant-bool-if"},
		},
		"one case": {
			body: "switch n { case 1: println() }",
			want: []string{"no-single-case-switch"}, off: "no-single-case-switch",
		},
		"one case with a break": {
			body: "switch n { case 1: println(); break }",
			want: []string{"no-useless-break"}, off: "no-useless-break",
		},
		"one case and a default before it": {
			body: "switch n { default: println(); case 1: println(1) }",
			want: []string{"use-default-last"}, off: "use-default-last",
		},
		"two cases": {
			body: "switch n { case 1: println(); case 2: println(1) }",
			want: []string{"use-switch-default"}, off: "use-switch-default",
		},
		"only a fallthrough": {
			body: "switch n { case 1: fallthrough; case 2: println(); default: println(1) }",
			want: []string{"no-useless-fallthrough"}, off: "no-useless-fallthrough",
		},
		"a return at the end": {
			body: "_ = func() { println(); return }",
			want: []string{"no-useless-return"}, off: "no-useless-return",
		},
		"nothing but a return": {
			body: "_ = func() { return }",
			want: []string{"no-useless-return"}, off: "no-useless-return",
		},
		"code after a return": {
			body: "_ = func() { return; println(); return }",
			want: []string{"no-unreachable-code"},
		},
		"code after a break": {
			body: "switch n { case 1: break; println(); break; case 2: println(2); default: }",
			want: []string{"no-unreachable-code"},
		},
		"an error that may need more words": {
			body: "_ = func() error { if err := os.Remove(\"a\"); err != nil { return err }; return nil }",
			want: []string{"no-unwrapped-errors"},
			off:  "no-unwrapped-errors", without: []string{"no-redundant-if-return"},
		},
		"an error made here": {
			body: "_ = func() error { if err := errors.New(\"a\"); err != nil { return err }; return nil }",
			want: []string{"no-redundant-if-return"}, off: "no-redundant-if-return",
		},
	} {
		src := "package p\n\nimport (\"errors\"; \"os\")\n\nfunc f(n int, a, b bool) int {\n" + tt.body + "\n\nreturn n\n}\n"

		files := map[string]string{"a.go": src}
		if got := reported(neighbours, files); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}

		_, fixed := lintSources(t, files, newConfig(neighbours, false), Options{Write: true, Unsafe: true})
		for _, left := range reported(neighbours, fixed) {
			if !slices.Contains(tt.want, left) {
				t.Errorf("%s: %s speaks after the fixes, which give\n%s", name, left, fixed["a.go"])
			}
		}

		if tt.off == "" {
			continue
		}

		others := maps.Clone(neighbours)
		delete(others, tt.off)

		if got := reported(others, files); !slices.Equal(got, tt.without) {
			t.Errorf("%s without %s: got %q, want %q", name, tt.off, got, tt.without)
		}
	}
}

// Two blocks can lose their braces at the same time, and the names of the inner one must not get into the
// block around both.
func TestFixes_NestedElses(t *testing.T) {
	const head = "package p\n\nfunc f(a, b int) {\n\tn := a\n\tprintln(n)\n\n\tif a > 1 {\n\t\treturn\n\t}"

	cfg := newConfig(warn("no-superfluous-else", "use-early-return"), false)

	for name, tt := range map[string]struct{ inner, after, want string }{
		"a name of the function, in an else": {
			"if b > 1 { return } else { n, m := b, 1; println(n, m) }", "println(n)",
			"if b > 1 { return } else { n, m := b, 1; println(n, m) }; println(n)",
		},
		"a name of the function, in an if": {
			"if b > 1 { n, m := b, 1; println(n, m) } else { return }", "println(n)",
			"if b > 1 { n, m := b, 1; println(n, m) } else { return }; println(n)",
		},
		"a new name, in an else": {
			"if b > 1 { return } else { m := b; println(m) }", "",
			"if b > 1 { return }; m := b; println(m)",
		},
		"a new name, in an if": {
			"if b > 1 { m := b; println(m) } else { return }", "",
			"if b <= 1 { return }; m := b; println(m)",
		},
	} {
		src := tidy(t, head+" else {\n"+tt.inner+"\n}\n"+tt.after+"\n}\n")

		_, fixed := lintSources(t, map[string]string{"a.go": src}, cfg, Options{Write: true})
		if got, want := tidy(t, fixed["a.go"]), tidy(t, head+"\n"+tt.want+"\n}\n"); got != want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, want)
		}
	}
}

// tidy returns code with a line for each statement and no empty ones.
func tidy(t *testing.T, src string) string {
	t.Helper()

	code, err := format.Source([]byte(strings.NewReplacer("{ ", "{\n", " }", "\n}", "; ", "\n").Replace(src)))
	if err != nil {
		t.Fatal(err)
	}

	return strings.ReplaceAll(string(code), "\n\n", "\n")
}

// The golden files are formatted and have the line ends of Unix. A fix must do the same in other files.
func TestFixes_OtherLayouts(t *testing.T) {
	t.Parallel()

	for name, cfg := range singleRuleConfigs(t) {
		dir := filepath.Join(goldenRules, name)

		for file, src := range readSources(t, dir) {
			golden := filepath.Join(dir, strings.TrimSuffix(file, ".go"))

			want, ok := readText(t, golden+".unsafe.golden")
			if !ok {
				want, ok = readText(t, golden+".golden")
			}

			if !ok {
				continue // it has nothing to fix
			}

			for layout, text := range map[string]string{
				"Windows line ends": strings.ReplaceAll(src, "\n", "\r\n"),
				"spaces":            strings.ReplaceAll(src, "\t", "   "),
			} {
				path := filepath.Join(t.TempDir(), file)
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}

				if _, err := New(cfg, Options{Write: true, Unsafe: true}).ProcessPath(path); err != nil {
					t.Fatal(err)
				}

				fixed, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}

				got := string(fixed)
				if ends := strings.Count(got, "\r\n"); ends > 0 && ends < strings.Count(got, "\n") {
					t.Errorf("%s/%s, %s: the fixes mix line ends", name, file, layout)
				}

				formatted, err := format.Source(fixed)
				if got := strings.ReplaceAll(string(formatted), "\r\n", "\n"); err != nil || got != want {
					t.Errorf("%s/%s, %s (%v): got\n%s\nwant\n%s", name, file, layout, err, got, want)
				}
			}
		}
	}
}
