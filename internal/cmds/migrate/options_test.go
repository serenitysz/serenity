package migrate

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// The options of Revive can be written with or without dashes, and a text can have spaces after its commas.
func TestReviveOptions(t *testing.T) {
	for _, tt := range [][3]string{
		{"add-constant", `[{ ignore-funcs = "os\\.Exit, ^fmt\\.", allow-ints = "10" }]`, `{"no-magic-numbers":{"severity":"warn","allow":[10],"allowIn":["os\\.Exit","^fmt\\."]},"no-repeated-strings":{"severity":"warn","max":2,"allowIn":["os\\.Exit","^fmt\\."]}}`},
		{"add-constant", `[{ ignoreFuncs = "" }]`, `{"no-magic-numbers":"warn","no-repeated-strings":{"severity":"warn","max":2}}`},
		{"context-as-argument", `[{ allow-types-before = "*testing.T, app.Test,testing.TB,,*sql.DB" }]`, `{"use-context-first":{"severity":"warn","allow":["app.Test","*sql.DB"]}}`},
		{"context-as-argument", `[{ allowTypesBefore = "*testing.T" }]`, `{"use-context-first":"warn"}`},
		{"dot-imports", `[{ allowedPackages = ["fmt", "github.com/a/b"] }]`, `{"no-dot-imports":{"severity":"warn","allow":["fmt","github.com/a/b"]}}`},
		{"dot-imports", `[{ allowed-packages = [] }]`, `{"no-dot-imports":"warn"}`},
		{"error-strings", `[" fail.New ", "status.Error"]`, `{"use-error-string-format":{"severity":"warn","functions":["fail.New","status.Error"]}}`},
		{"import-alias-naming", `[{ denyRegex = "^v\\d+$" }]`, `{"use-import-alias-pattern":{"severity":"warn","pattern":".","deny":["^v\\d+$"]}}`},
		{"imports-blocklist", `["**/a", "b/**/c", "d/**", "**", "e**"]`, `{"no-restricted-imports":{"severity":"warn","packages":["...",".../a","b/.../c","d/..."]}}`},
		{"line-length-limit", `[100]`, `{"max-line-length":{"severity":"warn","max":100,"tabWidth":4}}`},
		{"line-length-limit", `[{ excludes = [] }]`, `{"max-line-length":{"severity":"warn","max":80,"tabWidth":4}}`},
	} {
		r := migrated(t, "[rule."+tt[0]+"]\narguments = "+tt[1]+"\n", Options{Path: "revive.toml"})
		if got := inline(t, r.Config.Linter.Rules); got != tt[2] {
			t.Errorf("%s %s\ngot  %s\nwant %s", tt[0], tt[1], got, tt[2])
		}

		if got := inline(t, r.Differences); strings.Contains(got, "e** cannot be blocked here") != (tt[0] == "imports-blocklist") {
			t.Errorf("%s %s: got the differences %s", tt[0], tt[1], got)
		}
	}
}

// What a list of depguard allows and denies depends on its mode.
func TestDepguardModes(t *testing.T) {
	const lists = `allow: [$gostd, github.com/a/, "github.com/b$", io/fs, "github.com/a/old/new"], deny: [{ pkg: io, desc: why }, { pkg: github.com/a/old }, { pkg: "reflect$" }]`

	for settings, want := range map[string]string{
		lists:                           `{"severity":"error","packages":{"...":"","github.com/a/old/...":"","io/...":"why","reflect":""},"allow":["std","github.com/a/...","github.com/b"]}`,
		`list-mode: original, ` + lists: `{"severity":"error","packages":{"...":"","github.com/a/old/...":"","io/...":"why","reflect":""},"allow":["std","github.com/a/...","github.com/b"]}`,
		`list-mode: Strict, ` + lists:   `{"severity":"error","packages":{"...":"","github.com/a/old/...":"","io/...":"why","reflect":""},"allow":["std","github.com/a/...","github.com/b","io/fs/...","github.com/a/old/new/..."]}`,
		`list-mode: lax, ` + lists:      `{"severity":"error","packages":{"github.com/a/old/...":"","io/...":"why","reflect":""},"allow":["io/fs/...","github.com/a/old/new/..."]}`,

		`list-mode: strict, deny: [{ pkg: "log$" }]`:         `{"severity":"error","packages":["...","log"]}`,
		`list-mode: lax, deny: [{ pkg: log }]`:               `{"severity":"error","packages":["log/..."]}`,
		`allow: [log], deny: [{ pkg: "log$" }]`:              `{"severity":"error","packages":["...","log"],"allow":["log/..."]}`,
		`allow: [$gostd], deny: [{ pkg: $gostd, desc: "" }]`: `{"severity":"error","packages":["...","std"]}`,
	} {
		r := migrated(t, "version: \"2\"\nlinters:\n  default: none\n  enable: [depguard]\n  settings: { depguard: { rules: { main: { "+settings+" } } } }\n",
			Options{Path: ".golangci.yml"})

		if got := inline(t, r.Config.Linter.Rules["no-restricted-imports"]); got != want || len(r.Differences) > 0 {
			t.Errorf("%s\ngot  %s\nwant %s\nand the differences %v", settings, got, want, r.Differences)
		}
	}
}

// Without a list, or with one that denies nothing.
func TestDepguardWithoutLists(t *testing.T) {
	const start = "version: \"2\"\nlinters: { default: none, enable: [depguard, nakedret]"

	r := migrated(t, start+" }\n", Options{Path: ".golangci.yml"})
	if got := inline(t, r.Config.Linter.Rules["no-restricted-imports"]); got != `{"severity":"error","packages":["..."],"allow":["std"]}` {
		t.Errorf("without lists: got %s", got)
	}

	r = migrated(t, start+", settings: { depguard: { rules: { a: { list-mode: lax, allow: [fmt, \"x*\"] } } } } }\n", Options{Path: ".golangci.yml"})
	if _, on := r.Config.Linter.Rules["no-restricted-imports"]; on || !slices.Equal(r.Unmatched, []string{"depguard"}) {
		t.Errorf("a list that allows all: got %v and the unmatched %v", r.Config.Linter.Rules, r.Unmatched)
	}

	if got := inline(t, r.Differences); got != `[{"about":"depguard","text":"x*/... cannot be allowed here"}]` {
		t.Errorf("a list that allows all: got the differences %s", got)
	}
}

// gomodguard is about the modules that go.mod requires, so the module itself and the standard library stay.
func TestGomodguardAllowed(t *testing.T) {
	const blocked = `blocked: { modules: [{ github.com/a/old: { reason: old } }] }`

	for _, tt := range []struct{ version, settings, mod, want, note string }{
		{
			"gomodguard", `allowed: { modules: [github.com/a/b], domains: [golang.org] }, ` + blocked, "module example.com/me // why\n\ngo 1.26\n",
			`{"severity":"error","packages":{"...":"","github.com/a/old/...":"old"},"allow":["std","example.com/me/...","github.com/a/b/...","golang.org/..."]}`, "",
		},
		{
			"gomodguard", `allowed: { modules: [], domains: [] }, ` + blocked, "module example.com/me\n",
			`{"severity":"error","packages":{"github.com/a/old/...":"old"}}`, "",
		},
		{
			"gomodguard", `allowed: { modules: [github.com/a/b] }, ` + blocked, "go 1.26\n",
			`{"severity":"error","packages":{"github.com/a/old/...":"old"}}`, "what it allows was left out, as no go.mod says which packages are your own",
		},
		{
			"gomodguard_v2", `allowed: [{ module: " github.com/a/b" }, { module: github.com/c, match-type: prefix, version: "> 1" }], blocked: [{ module: github.com/a/old, reason: old }]`, "\nmodule \"example.com/me\"\n",
			`{"severity":"error","packages":{"...":"","github.com/a/old/...":"old"},"allow":["std","example.com/me/...","github.com/a/b/...","github.com/c/..."]}`, "github.com/c is allowed in any version here",
		},
		{
			"gomodguard_v2", `allowed: [{ module: github.com/a/b }, { module: "^github\\.com/c", match-type: regex }], blocked: [{ module: github.com/a/old, reason: old }]`, "module example.com/me\n",
			`{"severity":"error","packages":{"github.com/a/old/...":"old"}}`, `^github\.com/c/... cannot be allowed here, so all others are allowed too`,
		},
		{
			"gomodguard", `blocked: { modules: [{ github.com/a/old: { reason: old } }], local_replace_directives: true }`, "module example.com/me\n",
			`{"severity":"error","packages":{"github.com/a/old/...":"old"}}`, localReplaces,
		},
	} {
		// Its folder is above the one of the config.
		if err := os.WriteFile(filepath.Join(filepath.Dir(t.TempDir()), "go.mod"), []byte(tt.mod), 0o644); err != nil {
			t.Fatal(err)
		}

		r := migrated(t, "version: \"2\"\nlinters:\n  default: none\n  enable: ["+tt.version+"]\n  settings: { "+tt.version+": { "+tt.settings+" } }\n",
			Options{Path: ".golangci.yml"})

		if got := inline(t, r.Config.Linter.Rules["no-restricted-imports"]); got != tt.want {
			t.Errorf("%s: %s\ngot  %s\nwant %s", tt.version, tt.settings, got, tt.want)
		}

		var notes []string
		for _, note := range r.Differences {
			notes = append(notes, note.Text)
		}

		if got := strings.Join(notes, "\n"); got != tt.note {
			t.Errorf("%s: %s: got the differences %q, want %q", tt.version, tt.settings, got, tt.note)
		}
	}
}

// A line that an exclusion is about can be longer here too, in all files.
func TestExclusionsOfLongLines(t *testing.T) {
	for _, tt := range []struct{ linters, exclusion, want, note string }{
		{"lll", `source: "^//go:generate ", linters: [lll]`, `,"allow":["^//go:generate "]`, ""},
		{"revive", `source: "^//(go:generate|sys) ", text: "^line-length-limit: ", linters: [revive]`, `,"tabWidth":4,"allow":["^//(go:generate|sys) "]`, ""},
		{"lll, revive", `source: want, linters: [lll, revive]`, `,"tabWidth":4,"allow":["want"]`, ""},
		{"lll, revive", `source: want, linters: [lll]`, `,"tabWidth":4`, ""}, // the other one still finds them
		{"lll", `source: want, path: a\.go, linters: [lll]`, "", "its exclusion by source has no equivalent: want"},
		{"lll", `source: want, path-except: a\.go, linters: [lll]`, "", "its exclusion by source has no equivalent: want"},
		{"lll", `source: want, text: characters, linters: [lll]`, "", "its exclusion by text has no equivalent: characters"},
	} {
		r := migrated(t, `version: "2"
linters:
  default: none
  enable: [`+tt.linters+`]
  settings: { lll: { line-length: 90 }, revive: { rules: [{ name: line-length-limit, arguments: [90] }] } }
  exclusions: { rules: [{ `+tt.exclusion+` }] }
`, Options{Path: ".golangci.yml"}, "a.go")

		if got := inline(t, r.Config.Linter.Rules["max-line-length"]); got != `{"severity":"error","max":90`+tt.want+`}` {
			t.Errorf("%s: %s\ngot  %s\nwant %s", tt.linters, tt.exclusion, got, tt.want)
		}

		var note string
		for _, one := range r.Differences {
			note += one.Text
		}

		if note != tt.note {
			t.Errorf("%s: %s: got the differences %q, want %q", tt.linters, tt.exclusion, note, tt.note)
		}
	}
}

// Whether a line is too long without the comment of the other linter depends on the width of its tabs.
func TestCommentsOfLinesWithTabs(t *testing.T) {
	const (
		start = "package a\n\nfunc a() {\n\tif true {\n\t\t"
		line  = `f("0123456789012345678901234567890123456789012345678901")` // 57 characters
		end   = "\n\t}\n}\n"
	)

	for tabWidth, limit := range map[int]int{1: 59, 4: 65, 8: 73} {
		for limit, want := range map[int]string{limit: "", limit - 1: "// @serenity-ignore max-line-length: motive\n\t\t"} {
			config := fmt.Sprintf(`version: "2"
linters:
  default: none
  enable: [lll]
  settings: { lll: { line-length: %d, tab-width: %d } }
`, limit, tabWidth)

			if _, got := changed(t, config, start+line+" //nolint:lll // motive"+end); got != start+want+line+end {
				t.Errorf("a limit of %d with tabs of %d: got\n%s", limit, tabWidth, got)
			}
		}
	}
}

// The settings for two rules there that are one here report all that either of them does.
func TestStrictest(t *testing.T) {
	a := rules.RuleConfig{
		Severity: "warn", Max: limit(10), AllowIn: []string{"a", "b"}, Skip: []string{"comments", "blank-lines"},
		Functions: []string{"b", "a"}, Deny: []string{"x"}, Allow: []any{1.0, 2.0},
	}
	b := rules.RuleConfig{
		Severity: "error", Max: limit(20), TabWidth: limit(4), AllowIn: []string{"b", "c"}, Skip: []string{"comments"},
		Functions: []string{"c", "b"}, Allow: []any{2.0},
	}
	want := rules.RuleConfig{
		Severity: "error", Max: limit(10), TabWidth: limit(4), AllowIn: []string{"b"}, Skip: []string{"comments"},
		Functions: []string{"a", "b", "c"}, Deny: []string{"x"}, Allow: []any{2.0},
	}

	for _, got := range []rules.RuleConfig{strictest(a, b), strictest(b, a), strictest(strictest(a, b), b)} {
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got  %+v\nwant %+v", got, want)
		}
	}

	plain := rules.RuleConfig{Severity: "warn"}
	if got := strictest(rules.RuleConfig{Severity: "info", AllowIn: []string{"a"}, Skip: []string{"comments"}, Allow: []any{"a"}}, plain); !reflect.DeepEqual(got, plain) {
		t.Errorf("got %+v, want %+v", got, plain)
	}
}

// Whatever two lists of imports have, both in one block what either of them does, and nothing else.
func TestStrictestImports(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	patterns := []string{"...", "std", "log/...", "log", "log/slog", "x.y/...", "x.y/a/...", "x.y/a", "x.y/a/b/..."}
	paths := []string{"fmt", "log", "log/slog", "log/slog/internal", "x.y", "x.y/a", "x.y/a/b", "x.y/a/b/c", "x.y/a/c", "x.y/c/b", "z.w/a"}

	some := func() (set rules.RuleConfig) {
		set.Packages = rules.Imports{}

		for _, pattern := range patterns {
			switch random.IntN(4) {
			case 0:
				set.Packages[pattern] = ""
			case 1:
				set.Allow = append(set.Allow, pattern)
			}
		}

		return set
	}

	wrong := map[string]int{}

	for range 5000 {
		a, b := some(), some()
		one := strictest(a, b)

		for _, path := range paths {
			if want := blocks(&a, path) || blocks(&b, path); blocks(&one, path) != want {
				wrong[fmt.Sprint(path, " ", want)]++
				if len(wrong) < 3 {
					t.Logf("%s: want %v\n%v but %v\n%v but %v\n%v but %v", path, want, slices.Sorted(maps.Keys(a.Packages)), a.Allow,
						slices.Sorted(maps.Keys(b.Packages)), b.Allow, slices.Sorted(maps.Keys(one.Packages)), one.Allow)
				}
			}
		}
	}

	if len(wrong) > 0 {
		t.Errorf("wrong: %v", wrong)
	}
}
