package linter

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// issuesOf returns the issues below root, as file:line rule severity.
func issuesOf(t *testing.T, cfg *rules.Config, opts Options) string {
	t.Helper()

	issues, err := New(cfg, opts).ProcessPath(cfg.Root)
	if err != nil {
		t.Fatal(err)
	}

	var got []string

	for _, issue := range issues {
		path := rules.RelPath(cfg.Root, issue.Path)
		got = append(got, fmt.Sprintf("%s:%d %s %s", path, issue.Line, rules.GetRuleName(issue.ID), issue.Severity.Name()))
	}

	slices.Sort(got)

	return strings.Join(got, "\n")
}

// The overrides that name a file change its rules in order, one key at a time.
func TestOverrides(t *testing.T) {
	const src = "package p\n\nfunc F(a, b, c int) int {\n\ta += 1\n\n\treturn a\n}\n"

	// All configs share a cache, which must not give one the issues of another.
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	root := writeFiles(t, map[string]string{"a.go": src, "a_test.go": src, "gen/b.go": src, "gen/b_test.go": src})
	atMost := func(n uint16) rules.RuleSet { return rules.RuleSet{"max-params": {Max: &n}} }
	in := func(set rules.RuleSet, files ...string) rules.Override {
		return rules.Override{Files: files, Rules: set}
	}

	for name, tt := range map[string]struct {
		overrides []rules.Override
		want      []string // what max-params and use-inc-dec find in a.go, a_test.go, gen/b.go and gen/b_test.go
	}{
		"none":     {nil, []string{"warn", "warn", "warn", "warn"}},
		"off":      {[]rules.Override{in(rules.RuleSet{"max-params": {Off: true}}, "*_test.go")}, []string{"warn", "", "warn", ""}},
		"two":      {[]rules.Override{in(rules.RuleSet{"max-params": {Off: true}}, "/a.go", "gen/b.go")}, []string{"", "warn", "", "warn"}},
		"limit":    {[]rules.Override{in(atMost(3), "gen/**")}, []string{"warn", "warn", "", ""}},
		"severity": {[]rules.Override{in(rules.RuleSet{"max-params": {Severity: "error"}}, "gen")}, []string{"warn", "warn", "error", "error"}},
		"unused": {[]rules.Override{{Off: true, Files: []string{"gen"}, Rules: rules.RuleSet{"max-params": {Off: true}}}, in(atMost(3), "/a.go")},
			[]string{"", "warn", "warn", "warn"}},
		"another rule": {
			[]rules.Override{in(warn("use-inc-dec"), "gen/b.go")}, []string{"warn", "warn", "warn inc", "warn"},
		},
		"both, on last": {
			[]rules.Override{in(rules.RuleSet{"max-params": {Off: true}}, "*_test.go"), in(rules.RuleSet{"max-params": {}}, "gen/**")},
			[]string{"warn", "", "warn", "warn"},
		},
		"both, off last": {
			[]rules.Override{in(rules.RuleSet{"max-params": {}}, "gen/**"), in(rules.RuleSet{"max-params": {Off: true}}, "*_test.go")},
			[]string{"warn", "", "warn", ""},
		},
		"both, merged": {
			[]rules.Override{in(atMost(3), "gen/**"), in(rules.RuleSet{"max-params": {Severity: "error"}}, "*_test.go")},
			[]string{"warn", "error", "", ""},
		},
	} {
		var want []string

		for i, file := range []string{"a.go", "a_test.go", "gen/b.go", "gen/b_test.go"} {
			severity, inc := strings.CutSuffix(tt.want[i], " inc")
			if severity != "" {
				want = append(want, file+":3 max-params "+severity)
			}

			if inc {
				want = append(want, file+":4 use-inc-dec warn")
			}
		}

		// The second cached run answers from the first.
		for _, cached := range []bool{false, true, true} {
			cfg := newConfig(rules.RuleSet{"max-params": {Severity: "warn", Max: new(uint16(2))}}, cached)
			cfg.Root, cfg.Linter.Overrides = root, tt.overrides

			if got := issuesOf(t, cfg, Options{}); got != strings.Join(want, "\n") {
				t.Errorf("%s, cached %v: got\n%s\nwant\n%s", name, cached, got, strings.Join(want, "\n"))
			}
		}
	}
}

// use-const looks at the whole package, whatever files it is on for.
func TestOverrides_UseConst(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	root := writeFiles(t, map[string]string{
		"a.go":      "package p\n\nvar kept = 1\n\nvar changed = 2\n",
		"b.go":      "package p\n\nvar other = 3\n\nvar moved = 4\n",
		"b_test.go": "package p\n\nvar inTest = 5\n\nfunc f() { changed++; moved++ }\n",
	})

	only := []rules.Override{{Files: []string{"b.go"}, Rules: warn("use-const")}}
	not := []rules.Override{{Files: []string{"*_test.go"}, Rules: rules.RuleSet{"use-const": {Off: true}}}}

	for name, tt := range map[string]struct {
		base      rules.RuleSet
		overrides []rules.Override
		want      string
	}{
		"everywhere":    {warn("use-const"), nil, "a.go:3 use-const warn\nb.go:3 use-const warn\nb_test.go:3 use-const warn"},
		"not in tests":  {warn("use-const"), not, "a.go:3 use-const warn\nb.go:3 use-const warn"},
		"in one file":   {rules.RuleSet{}, only, "b.go:3 use-const warn"},
		"off, then on":  {rules.RuleSet{"use-const": {Off: true, Severity: "info"}}, only, "b.go:3 use-const warn"},
		"in none, once": {rules.RuleSet{}, not, ""},
	} {
		for _, cached := range []bool{false, true, true} {
			cfg := newConfig(tt.base, cached)
			cfg.Root, cfg.Linter.Overrides = root, tt.overrides

			if got := issuesOf(t, cfg, Options{}); got != tt.want {
				t.Errorf("%s, cached %v: got\n%s\nwant\n%s", name, cached, got, tt.want)
			}
		}
	}
}

// What applies the fixes of a rule can differ between files, and so can whether it is on.
func TestOverrides_Fixes(t *testing.T) {
	const src, fixed = "package p\n\nfunc F(a int) int {\n\ta += 1\n\n\treturn a\n}\n",
		"package p\n\nfunc F(a int) int {\n\ta++\n\n\treturn a\n}\n"

	for name, tt := range map[string]struct {
		base, over rules.RuleConfig
		a, b       bool // whether --write fixes each file
	}{
		"on in one":            {rules.RuleConfig{Off: true}, rules.RuleConfig{}, false, true},
		"off in one":           {rules.RuleConfig{}, rules.RuleConfig{Off: true}, true, false},
		"applied in one":       {rules.RuleConfig{Fix: "none"}, rules.RuleConfig{Fix: "safe"}, false, true},
		"not applied in one":   {rules.RuleConfig{}, rules.RuleConfig{Fix: "none"}, true, false},
		"unsafe, then safe":    {rules.RuleConfig{Fix: "unsafe"}, rules.RuleConfig{Fix: "safe"}, false, true},
		"off, and safe in one": {rules.RuleConfig{Off: true, Fix: "safe"}, rules.RuleConfig{}, false, true},
	} {
		root := writeFiles(t, map[string]string{"a.go": src, "b.go": src})

		cfg := newConfig(rules.RuleSet{"use-inc-dec": &tt.base}, false)
		cfg.Root = root
		cfg.Linter.Overrides = []rules.Override{{Files: []string{"b.go"}, Rules: rules.RuleSet{"use-inc-dec": &tt.over}}}

		if _, err := New(cfg, Options{Write: true}).ProcessPath(root); err != nil {
			t.Fatal(err)
		}

		for file, want := range map[string]bool{"a.go": tt.a, "b.go": tt.b} {
			got, err := os.ReadFile(filepath.Join(root, file))
			if err != nil {
				t.Fatal(err)
			}

			if string(got) != map[bool]string{false: src, true: fixed}[want] {
				t.Errorf("%s: %s is fixed: %v, want %v", name, file, !want, want)
			}
		}
	}
}

// The patterns of a config are for the files below its folder, so the same text in another one finds other issues.
func TestCacheOfTheSameConfigInAnotherFolder(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	const src = "package p\n\nfunc F(a, b int) {}\n"

	root := writeFiles(t, map[string]string{"x.go": src, "a/x.go": src})

	for folder, want := range map[string]string{"": filepath.Join("a", "x.go"), "a": "x.go"} {
		cfg := newConfig(rules.RuleSet{"max-params": {Max: new(uint16(1))}}, true)
		cfg.Root = filepath.Join(root, folder)
		cfg.Linter.Overrides = []rules.Override{{Files: []string{"/x.go"}, Rules: rules.RuleSet{"max-params": {Off: true}}}}

		issues, err := New(cfg, Options{}).ProcessPath(root)
		if err != nil || len(issues) != 1 || issues[0].Path != filepath.Join(root, want) {
			t.Errorf("with the config of %q: got %+v (%v), want an issue in %s", folder, issues, err, want)
		}
	}
}

// The cache does not know which files the config leaves out, so it must answer the same for any.
func TestCacheWithOtherFilesSettings(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	root := writeFiles(t, map[string]string{
		"a.go":     "package p\n\nvar level = 1\n\nvar kept = 2\n",
		"b.go":     "package p\n\n// A comment that makes this file the largest one of the package.\nfunc up() { level++ }\n\nvar own = 3\n",
		"gen/c.go": "package gen\n\nvar other = 4\n",
	})

	for i, files := range []rules.FilesConfig{
		{},
		{Exclude: []string{"b.go"}},
		{MaxSize: 50},
		{Exclude: []string{"gen", "a.go"}},
		{Generated: rules.GeneratedLint},
		{},
		{Exclude: []string{"b.go"}, MaxSize: 50},
	} {
		run := func(cached bool) string {
			cfg := newConfig(warn("use-const"), cached)
			cfg.Root, cfg.Files = root, files

			return issuesOf(t, cfg, Options{})
		}

		if got, want := run(true), run(false); got != want {
			t.Errorf("%d: with a cache got\n%s\nwant\n%s", i, got, want)
		}
	}
}
