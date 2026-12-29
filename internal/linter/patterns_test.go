package linter

import (
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// The patterns move along with the walk. They say the same as looking at the whole path of each folder and file,
// wherever the run starts and wherever the config is.
func TestPatternsAlongTheWalk(t *testing.T) {
	t.Parallel()

	const src = "package p\n\nfunc F(a, b int) {}\n"

	files := map[string]string{}
	for _, path := range strings.Fields("x.go a/x.go a/y.go a/b/x.go a/b/c/y.go a/b/gen/x.go a/gen/y.go b/x.go b/a/y.go b/a/b/x.go gen/x.go gen/a/y.go c/gen.go/x.go") {
		files[path] = src
	}

	top := writeFiles(t, files)
	r := rand.New(rand.NewPCG(7, 8))
	folders := []string{"", "a", "a/b", "b", "b/a", "gen", "c"}

	pattern := func() string {
		names := []string{"a", "b", "gen", "x.go", "y.go", "*.go", "**", "*", "[ab]", "g*"}
		segments := make([]string, 1+r.IntN(3))

		for i := range segments {
			segments[i] = names[r.IntN(len(names))]
		}

		return []string{"", "/", "**/"}[r.IntN(3)] + strings.Join(segments, "/") + []string{"", "", "/"}[r.IntN(3)]
	}
	patterns := func() []string {
		all := make([]string, r.IntN(3))
		for i := range all {
			all[i] = pattern()
		}

		return all
	}

	excluded, changed := 0, 0

	for range 1500 {
		cfg := newConfig(rules.RuleSet{"max-params": {Max: new(uint16(1)), Severity: "info"}}, false)
		cfg.Root = filepath.Join(top, folders[r.IntN(len(folders))])
		cfg.Files.Exclude = patterns()

		for _, severity := range []string{"warn", "error"} {
			cfg.Linter.Overrides = append(cfg.Linter.Overrides, rules.Override{
				Files: append(patterns(), pattern()), Rules: rules.RuleSet{"max-params": {Severity: severity}},
			})
		}

		target := filepath.Join(top, folders[r.IntN(len(folders))])
		if r.IntN(4) == 0 {
			target = filepath.Join(top, "a", "b", "x.go")
		}

		var want []string

		for path := range files {
			path = filepath.Join(top, filepath.FromSlash(path))
			if path != target && !strings.HasPrefix(path, target+string(filepath.Separator)) {
				continue
			}

			names := func(path string) []string { return strings.Split(rules.RelPath(cfg.Root, path), "/") }
			covers := func(folder string) bool {
				in := names(folder)
				return rules.Globs(nil).Add(0, cfg.Files.Exclude...).Enter(slices.DeleteFunc(in, func(name string) bool { return name == "." })...).Cover()
			}
			matches := func(patterns []string) bool {
				return slices.ContainsFunc(patterns, func(p string) bool { return rules.CompileGlob(p).Match(names(path)) })
			}

			skipped := matches(cfg.Files.Exclude)
			for folder := filepath.Dir(path); len(folder) >= len(target) && !skipped; folder = filepath.Dir(folder) {
				skipped = covers(folder)
			}

			if skipped {
				excluded++
				continue
			}

			severity := "info"
			for _, over := range cfg.Linter.Overrides {
				if matches(over.Files) {
					severity = over.Rules["max-params"].Severity
					changed++
				}
			}

			want = append(want, path+" "+severity)
		}

		issues, err := New(cfg, Options{}).ProcessPath(target)
		if err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, issue := range issues {
			got = append(got, issue.Path+" "+issue.Severity.Name())
		}

		slices.Sort(got)
		slices.Sort(want)

		if !slices.Equal(got, want) {
			t.Fatalf("config in %s, target %s, exclude %q, overrides %+v:\ngot  %q\nwant %q", cfg.Root, target, cfg.Files.Exclude, cfg.Linter.Overrides, got, want)
		}
	}

	if excluded < 1000 || changed < 1000 {
		t.Errorf("%d files excluded and %d changed say little", excluded, changed)
	}
}
