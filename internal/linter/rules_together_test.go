package linter

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// asks has the rules that say something else when another one is on: the names that some suggest have the
// initialisms that use-initialisms wants, and an error that needs more context is not one to return as it is.
var asks = map[string]string{
	"use-go-naming": "use-initialisms", "use-lowercase-locals": "use-initialisms", "no-redundant-if-return": "no-unwrapped-errors",
}

// A rule finds in its golden folder what it finds alone when all the others are on too.
func TestRulesTogether(t *testing.T) {
	t.Parallel()

	for _, f := range fixtures(t) {
		if rules.RuleNamed(f.name) == nil {
			continue
		}

		t.Run(f.name, func(t *testing.T) {
			cfg := everyRule(t)
			cfg.Linter.Rules = cfg.Linter.Rules.With(f.cfg.Linter.Rules)
			delete(cfg.Linter.Rules, asks[f.name])

			compareLines(t, linesOfRule(lint(t, New(cfg, Options{}), f.src), f.name),
				linesOfRule(lint(t, New(f.cfg, Options{}), f.src), f.name))
		})
	}
}

// All the rules find in random code what each one finds alone.
func TestRulesOneByOne(t *testing.T) {
	t.Parallel()

	const files = 25

	m := newMixer(t)
	cfg := everyRule(t)

	src := make([]map[string]string, files)
	together := make([][]rules.Issue, files)

	for i := range src {
		src[i] = map[string]string{"a.go": m.file(rand.New(rand.NewPCG(uint64(i), 0)))}
		together[i] = lint(t, New(cfg, Options{}), src[i])
	}

	for _, name := range rules.LintRules() {
		t.Run(name, func(t *testing.T) {
			alone := *cfg
			alone.Linter.Rules = rules.RuleSet{name: cfg.Linter.Rules[name]}

			if other := asks[name]; other != "" {
				alone.Linter.Rules[other] = cfg.Linter.Rules[other]
			}

			l := New(&alone, Options{})

			for i := range src {
				compareLines(t, linesOfRule(together[i], name), linesOfRule(lint(t, l, src[i]), name))
			}
		})
	}
}

// linesOfRule returns the lines that show the issues of a rule.
func linesOfRule(issues []rules.Issue, name string) []string {
	return issueLines(slices.DeleteFunc(slices.Clone(issues), func(i rules.Issue) bool {
		return rules.GetRuleName(i.ID) != name
	}))
}
