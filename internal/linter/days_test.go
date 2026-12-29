package linter

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// The cache answers on every day with the same issues, and on no other one, also after a fix next to the comment.
func TestCache_DaysOfASuppression(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	dir := writeFiles(t, map[string]string{
		"a.go": "package p\n\nfunc get() int { return 42 } // @serenity-ignore no-magic-numbers until 2027-03-01: soon\n",
		"b.go": "package p\n\nfunc add(n int) int {\n\tn += 1\n\treturn n\n}\n",
	})
	cfg := newConfig(rules.RuleSet{"no-magic-numbers": {Severity: "error"}, "use-inc-dec": {Severity: "warn"}}, true)

	const (
		fixable = "b.go:4 use-inc-dec 1"
		expired = "a.go:3 expired-suppression 2"
	)

	for _, step := range []struct {
		today  string
		write  bool
		cached bool // whether the cache has the answer already
		want   []string
	}{
		{"2027-02-01", false, false, []string{fixable}},
		{"2027-02-01", false, true, []string{fixable}},
		{"2027-03-01", false, true, []string{fixable}},
		{"2027-03-02", false, false, []string{expired, fixable}},
		{"2028-01-01", false, true, []string{expired, fixable}},
		{"2027-03-01", false, false, []string{fixable}}, // the clock was wrong
		{"2027-03-01", true, true, []string{fixable}},
		{"2027-03-01", false, true, nil},
		{"2027-03-02", false, false, []string{expired}},
		{"2027-03-03", false, true, []string{expired}},
	} {
		l := New(cfg, Options{Write: step.write})
		l.today = rules.ParseDay(step.today)
		l.main.cache.today = l.today

		if hit := cacheHit(t, l, dir, filepath.Join(dir, "a.go"), filepath.Join(dir, "b.go")); hit != step.cached {
			t.Errorf("%+v: the cache has it: %v", step, hit)
		}

		issues, err := l.ProcessPath(dir)
		if err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, issue := range issues {
			got = append(got, fmt.Sprintf("%s:%d %s %d", filepath.Base(issue.Path), issue.Line, rules.GetRuleName(issue.ID), issue.Severity))
		}

		if !slices.Equal(got, step.want) {
			t.Errorf("%+v: got %q", step, got)
		}

		if l.Suppressed() != 1 {
			t.Errorf("%+v: the comment hides %d issues", step, l.Suppressed())
		}
	}
}
