package migrate

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// The rules about older ways to write something have no settings, here or there.
func TestReviveRulesOfOlderCode(t *testing.T) {
	for name, want := range map[string]string{
		"redundant-build-tag":      `{"no-redundant-build-tags":"warn"}`,
		"redundant-test-main-exit": `{"no-redundant-test-main-exit":"warn"}`,
		"unnecessary-format":       `{"no-redundant-format":"warn","use-errors-new":"warn"}`,
		"use-any":                  `{"use-any":"warn"}`,
		"use-errors-new":           `{"use-errors-new":"warn"}`,
		"use-fmt-print":            `{"use-fmt-print":"warn"}`,
		"use-new":                  `{"use-new":"warn"}`,
		"use-slices-concat":        `{"use-slices-concat":"warn"}`,
		"use-slices-sort":          `{"use-slices-sort":"warn"}`,
		"use-waitgroup-go":         `{"use-waitgroup-go":"warn"}`,
	} {
		r := migrated(t, "[rule."+name+"]\n", Options{Path: "revive.toml"})

		if got := inline(t, r.Config.Linter.Rules); got != want || len(r.Unmatched) > 0 {
			t.Errorf("%s: got %s, and the unmatched %v", name, got, r.Unmatched)
		}
	}
}

func TestGolangciLintersOfOlderCode(t *testing.T) {
	const modernize = `"no-redundant-build-tags":"error","use-any":"error","use-new":"error",`

	for name, tt := range map[string]struct {
		linters   string
		similar   bool
		rules     string
		alike     []string
		unmatched []string
	}{
		"modernize": {
			"enable: [modernize]", false, `{` + modernize + `"use-slices-sort":"error","use-waitgroup-go":"error"}`,
			[]string{"modernize appendclipped"}, []string{"modernize"},
		},
		"modernize, disabled": {
			"enable: [modernize]\n  settings: { modernize: { disable: [any, plusbuild, newexpr, appendclipped] } }", false,
			`{"use-slices-sort":"error","use-waitgroup-go":"error"}`, nil, []string{"modernize"},
		},
		"modernize, similar": {
			"enable: [modernize]", true,
			`{` + modernize + `"use-slices-concat":"error","use-slices-sort":"error","use-waitgroup-go":"error"}`, nil, []string{"modernize"},
		},
		"similar": {
			"enable: [lll, forbidigo, perfsprint, staticcheck]\n  settings: { staticcheck: { checks: [S1032, S1039] } }", false,
			`{"max-line-length":{"severity":"error","max":120}}`,
			[]string{"forbidigo", "perfsprint", "staticcheck S1032", "staticcheck S1039"}, []string{"staticcheck"},
		},
		"similar, asked for": {
			"enable: [forbidigo, perfsprint]", true, `{"no-redundant-format":"error","use-errors-new":"error","use-fmt-print":"error"}`, nil, nil,
		},
		"forbidigo, other names": {
			"enable: [lll, forbidigo]\n  settings: { forbidigo: { forbid: [{ pattern: ^time\\.Now$ }] } }", true,
			`{"max-line-length":{"severity":"error","max":120}}`, nil, []string{"forbidigo"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := migrated(t, "version: \"2\"\nlinters:\n  default: none\n  "+tt.linters+"\n", Options{Path: ".golangci.yml", Similar: tt.similar})

			if got := inline(t, r.Config.Linter.Rules); got != tt.rules {
				t.Errorf("got the rules %s", got)
			}

			var alike []string
			for _, match := range r.Similar {
				alike = append(alike, match.From)
			}

			slices.Sort(alike)

			if alike = slices.Compact(alike); !slices.Equal(alike, tt.alike) || !slices.Equal(r.Unmatched, tt.unmatched) {
				t.Errorf("only similar: %v, unmatched: %v", alike, r.Unmatched)
			}
		})
	}
}

// A linter that is close to two rules here is in the report once.
func TestReportOfSimilarRules(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFiles(t, ".", "a.go")

	if err := os.WriteFile(".golangci.yml", []byte("version: \"2\"\nlinters: { default: none, enable: [lll, perfsprint] }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	if err := Run(&out, nil, Options{Preset: "none", Format: "pretty"}); err != nil {
		t.Fatal(err)
	}

	if want := "\ninfo  only similar here: perfsprint\n"; !strings.Contains(out.String(), want) {
		t.Errorf("the report does not have %q:\n%s", want, out.String())
	}
}
