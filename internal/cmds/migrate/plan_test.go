package migrate

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// However the rules there overlap, each file gets the settings of those that are for it, unless the
// report says that some do not.
func TestLayersKeepTheSettings(t *testing.T) {
	exprs := []string{
		`_test\.go$`, `^api/`, `(^|/)api/`, `(^|/)internal/`, `^cmd/main\.go$`, `(^|/)doc\.go$`, `\.pb\.go$`, `^api/v1/`, `^(cmd|web)/`,
	}
	project := newTestProject(t, "a.go", "a_test.go", "doc.go", "x.pb.go", "cmd/main.go", "cmd/main_test.go",
		"api/a.go", "api/a_test.go", "api/v1/a.pb.go", "api/v1/doc.go", "api/v1/a_test.go", "web/api/a.go",
		"web/api/a_test.go", "web/internal/doc.go", "web/internal/a_test.go", "internal/api/x.pb.go")
	random := rand.New(rand.NewPCG(1, 2))
	names := []string{"max-params", "no-magic-numbers", "no-restricted-imports"}
	wrong, checked := 0, 0

	for range 1000 {
		p := &plan{project: project}
		filters := func() (some []*filter) {
			for range random.IntN(3) {
				expr := exprs[random.IntN(len(exprs))]
				some = append(some, p.filter(expr, expr))
			}

			return some
		}

		for range 1 + random.IntN(6) {
			it := item{from: "x", rule: names[random.IntN(len(names))], only: filters(), except: filters()}
			it.set.Severity = []string{"info", "warn", "error"}[random.IntN(3)]

			switch it.rule {
			case "max-params":
				it.set.Max = limit(1 + random.IntN(3))
			case "no-restricted-imports":
				it.set.Packages = rules.Imports{[]string{"log", "os", "io"}[random.IntN(3)]: ""}
			}

			p.items = append(p.items, it)
		}

		items := slices.Clone(p.items)
		cfg := p.linterConfig("none")
		noted := 0

		for i, file := range project.there {
			for _, name := range names {
				want, got := off, off

				for _, it := range items {
					is := func(f *filter) bool { return f.re.MatchString(file) }
					if it.rule != name || it.only != nil && !slices.ContainsFunc(it.only, is) || slices.ContainsFunc(it.except, is) {
						continue
					}

					if want.Severity == rules.SeverityOff {
						want = it.set
					} else {
						want = strictest(want, it.set)
					}
				}

				if set, ok := cfg.Rules[name]; ok {
					got = *set
				}

				for _, over := range cfg.Overrides {
					set, ok := over.Rules[name]
					if ok && slices.ContainsFunc(over.Files, func(glob string) bool { return rules.CompileGlob(glob).Match(project.segments[i]) }) {
						got = *set
					}
				}

				if checked++; !reflect.DeepEqual(got, want) {
					noted++
				}
			}
		}

		if noted > 0 && !slices.ContainsFunc(p.notes, func(n note) bool { return strings.Contains(n.Text, "only the last one counts") }) {
			t.Fatalf("%d files get other settings and the report does not say so:\n%+v\n%+v", noted, items, cfg)
		}

		wrong += noted
	}

	if wrong*500 > checked {
		t.Errorf("%d of %d files get other settings", wrong, checked)
	}
}
