package config

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

// project writes files, by path, in a folder of their own, and returns it.
func project(t testing.TB, files map[string]string) string {
	t.Helper()

	root := t.TempDir()

	for name, src := range files {
		path := filepath.Join(root, filepath.FromSlash(name))

		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return root
}

func TestExtends(t *testing.T) {
	t.Parallel()

	root := project(t, map[string]string{
		"serenity.json": `{
			"$schema": "root", "linter": { "preset": "none", "rules": {
				"max-params": { "severity": "error", "max": 9, "fix": "none" }, "use-const": "warn", "no-dot-imports": "off",
				"no-restricted-imports": { "packages": ["log"] }, "no-magic-numbers": { "allow": [1, 2] }
			} },
			"files": { "maxSize": 100, "generated": "lint" }, "issues": { "max": 0, "failOn": "error" }, "git": { "base": "origin/main" }
		}`,
		"team.jsonc": `{
			// Two of the keys of the root, and one more.
			"extends": ["serenity.json"], "linter": { "rules": { "max-params": 7, "use-errorf": "info" } }, "files": { "maxSize": 0 },
		}`,
		"api/serenity.json": `{
			"linter": { "rules": { "max-params": "warn", "use-const": "off", "no-restricted-imports": { "packages": ["unsafe"] } } },
			"extends": "../team.jsonc", "issues": { "use": false, "max": 3 }
		}`,
		"off.json":  `{ "linter": { "use": false }, "cache": { "use": false }, "files": { "use": false, "maxSize": 1 } }`,
		"both.json": `{ "extends": ["team.jsonc", "off.json"], "linter": { "preset": "strict" } }`,
	})

	read := func(name string) *rules.Config {
		cfg, err := Read(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}

		return cfg
	}

	api := read("api/serenity.json")
	if api.Schema != "" || api.Extends != nil || api.Root != root {
		t.Errorf("got the schema %q, extends %q and the root %q", api.Schema, api.Extends, api.Root)
	}

	if want := (rules.FilesConfig{Generated: "lint"}); !reflect.DeepEqual(api.Files, want) {
		t.Errorf("files: got %+v, want %+v", api.Files, want)
	}

	if want := (rules.IssuesConfig{FailOn: "error"}); api.Issues != want {
		t.Errorf("issues: got %+v, want %+v", api.Issues, want)
	}

	if api.Git.Base != "origin/main" || api.Linter.Preset != "none" {
		t.Errorf("got the base %q and the preset %q", api.Git.Base, api.Linter.Preset)
	}

	for name, want := range map[string]rules.RuleConfig{
		"max-params":            {Severity: "warn", Max: new(uint16(7)), Fix: "none"},
		"use-const":             {Severity: "warn", Off: true},
		"no-dot-imports":        {Severity: "error", Off: true},
		"use-errorf":            {Severity: "info"},
		"no-restricted-imports": {Severity: "warn", Packages: rules.Imports{"unsafe": ""}},
		"no-magic-numbers":      {Severity: "warn", Allow: []any{1.0, 2.0}},
	} {
		if got := api.Linter.Rules[name]; got == nil || !reflect.DeepEqual(*got, want) {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}

	if len(api.Linter.Rules) != 6 {
		t.Errorf("got %d rules, want 6", len(api.Linter.Rules))
	}

	// The preset is the last one, below the rules of all the files.
	both := read("both.json")
	if !bool(both.Linter.Off) || !bool(both.Cache.Off) || both.Files.MaxSize != 0 || *both.Linter.Rules["max-params"].Max != 7 || !both.Linter.Rules.On("no-defer-in-loop") {
		t.Errorf("got %+v", both)
	}
}

// The lists add up, and a pattern is about the folder of its own file.
func TestExtendsLists(t *testing.T) {
	t.Parallel()

	const rule = `"rules": { "use-const": "off" }`

	root := project(t, map[string]string{
		"serenity.json": `{ "files": { "exclude": ["*.pb.go", "/gen", "api/old"] }, "linter": { "overrides": [
			{ "files": ["*_test.go", "cmd/**"], ` + rule + ` }, { "files": ["api/v1/x.go"], ` + rule + ` } ] } }`,
		"shared.json": `{ "files": { "exclude": ["mocks/", "**/internal/fake"] } }`,
		"api/v1/serenity.json": `{ "extends": ["../../shared.json", "../../serenity.json"], "files": { "exclude": ["gen/", "/old", "v1"] },
			"linter": { "overrides": [{ "files": ["a.go", "sub/*.go"], ` + rule + ` }] } }`,
		"ci/lint.json": `{ "extends": "../api/v1/serenity.json", "files": { "exclude": ["b"] } }`,
	})

	cfg, err := Read(filepath.Join(root, "api", "v1", "serenity.json"))
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"mocks/", "**/internal/fake", "*.pb.go", "/gen", "api/old", "gen/", "api/v1/old", "api/v1/**/v1"}
	if !slices.Equal(cfg.Files.Exclude, want) || cfg.Root != root {
		t.Errorf("exclude: got  %q in %s\nwant %q", cfg.Files.Exclude, cfg.Root, want)
	}

	var files [][]string
	for _, over := range cfg.Linter.Overrides {
		files = append(files, over.Files)
	}

	if want := [][]string{{"*_test.go", "cmd/**"}, {"api/v1/x.go"}, {"a.go", "api/v1/sub/*.go"}}; !reflect.DeepEqual(files, want) {
		t.Errorf("overrides: got %q, want %q", files, want)
	}

	// A config for the folder says the same there.
	there := For(filepath.Join(root, "api", "v1"), *cfg)
	if want := []string{"mocks/", "**/internal/fake", "*.pb.go", "gen/", "/old", "v1"}; !slices.Equal(there.Files.Exclude, want) {
		t.Errorf("for the folder: got %q, want %q", there.Files.Exclude, want)
	}

	if want := []string{"/x.go"}; len(there.Linter.Overrides) != 3 || !slices.Equal(there.Linter.Overrides[1].Files, want) {
		t.Errorf("for the folder: got %+v", there.Linter.Overrides)
	}

	if len(cfg.Files.Exclude) != 8 || cfg.Linter.Overrides[1].Files[0] != "api/v1/x.go" {
		t.Error("the config changed")
	}

	// From beside, the patterns that start from the other folder match nothing.
	_, err = Read(filepath.Join(root, "ci", "lint.json"))

	var keys []string
	for _, p := range exception.Problems(err) {
		keys = append(keys, p.Key+" "+p.Suggestion)
	}

	if want := []string{"files.exclude[1] old", "linter.overrides[0].files[1] **/sub/*.go"}; !slices.Equal(keys, want) {
		t.Errorf("from beside: got %q, want %q: %v", keys, want, err)
	}
}

func TestExtendsProblems(t *testing.T) {
	root := project(t, map[string]string{
		"serenity.json": `{}`, "dir/serenity.jsonc": `{}`, "base.json": `{}`, "base.yaml": `a: 1`, "other.jsonc": `{}`,
		"syntax.json": "{\n\t\"files\": }", "key.json": "{ \"extends\": \"base.json\",\n\"linters\": {} }",
		"a.json": `{ "extends": "b.json" }`, "b.json": "{\n\t\"extends\": [\"base.json\", \"./a.json\"] }",
		"idle.json":     `{ "linter": { "rules": { "use-map-style": "warn" } } }`,
		"override.json": `{ "linter": { "preset": "none", "overrides": [{ "files": ["*_test.go"], "rules": { "use-map-style": "warn" } }] } }`,
		"api/v1/a.go":   "package v1\n",
	})
	t.Chdir(filepath.Join(root, "api", "v1"))

	for src, want := range map[string]string{ // the first problem, its place and its suggestion
		`"extends": "../serenity.json"`:            `serenity.json:1:14 extends: there is no file "../serenity.json"; did you mean "../../serenity.json"? [../../serenity.json]`,
		`"extends": "../../../../serenity.json"`:   `serenity.json:1:14 extends: there is no file "../../../../serenity.json"; did you mean "../../serenity.json"? [../../serenity.json]`,
		`"extends": "../../dir/"`:                  `serenity.json:1:14 extends: "../../dir/" is a folder; did you mean "../../dir/serenity.jsonc"? [../../dir/serenity.jsonc]`,
		`"extends": ["../../base"]`:                `serenity.json:1:15 extends[0]: there is no file "../../base"; did you mean "../../base.json"? [../../base.json]`,
		`"extends": "../../other.json"`:            `serenity.json:1:14 extends: there is no file "../../other.json"; did you mean "../../other.jsonc"? [../../other.jsonc]`,
		`"extends": "../../base.jsonc"`:            `serenity.json:1:14 extends: there is no file "../../base.jsonc"; did you mean "../../base.json"? [../../base.json]`,
		`"extends": "nothing.json"`:                `serenity.json:1:14 extends: there is no file "nothing.json" []`,
		`"extends": "../../base.yaml"`:             `serenity.json:1:14 extends: "../../base.yaml" is not a .json or .jsonc file []`,
		`"extends": ""`:                            `serenity.json:1:14 extends: the path is empty []`,
		`"extends": "https://a.b/serenity.json"`:   `serenity.json:1:14 extends: "https://a.b/serenity.json" is a URL, and a config can only extend files []`,
		`"extends": {}`:                            `serenity.json:1:14 extends must be a path or a list of paths, not an object []`,
		`"extends": null`:                          `serenity.json:1:14 extends must be a path or a list of paths, not null []`,
		`"extends": ["../../base.json", 1]`:        `serenity.json:1:34 extends[1] must be a string, not 1 []`,
		`"linter": {}, "extends": [[]]`:            `serenity.json:1:29 extends[0] must be a string, not a list []`,
		`"extends": "serenity.json"`:               `serenity.json:1:14 extends: the files extend each other in a circle: serenity.json → serenity.json []`,
		`"extends": "../../a.json"`:                `../../b.json:2:27 extends[1]: the files extend each other in a circle: ../../a.json → ../../b.json → ../../a.json []`,
		`"extends": "../../syntax.json"`:           `../../syntax.json:2:11 invalid JSON: invalid character '}' looking for beginning of value []`,
		`"extends": "../../key.json"`:              `../../key.json:2:1 unknown key "linters"; did you mean "linter"? [linter]`,
		`"extends": "../../idle.json"`:             `../../idle.json:1:26 linter.rules.use-map-style does nothing without "style" []`,
		`"extends": "../../override.json"`:         `../../override.json:1:84 linter.overrides[0].rules.use-map-style does nothing without "style" []`,
		`"extend": "../../base.json"`:              `serenity.json:1:3 unknown key "extend"; did you mean "extends"? [extends]`,
		`"files": { "extends": [] }`:               `serenity.json:1:14 "extends" goes in the top level [extends]`,
		`"extends": [], "extends": "x.json"`:       `serenity.json:1:18 duplicate key "extends"; keep one of them []`,
		`"\u0065xtends": "x.json"`:                 `serenity.json:1:19 extends: there is no file "x.json" []`,
		`"extends": ["../../a.json", "none.json"]`: `../../b.json:2:27 extends[1]: the files extend each other in a circle: ../../a.json → ../../b.json → ../../a.json []`,
		// These are fine.
		`"extends": []`: "", `"extends": ["../../base.json", "../../base.json"]`: "",
		`"extends": "../../idle.json", "linter": { "rules": { "use-map-style": "off" } }`:               "",
		`"extends": "../../idle.json", "linter": { "rules": { "use-map-style": { "style": "make" } } }`: "",
	} {
		writeConfig(t, "serenity.json", "{ "+src+" }")

		_, err := Read("serenity.json")
		problems := exception.Problems(err)

		if want == "" {
			if err != nil {
				t.Errorf("%s: %v", src, err)
			}

			continue
		}

		if len(problems) == 0 {
			t.Errorf("%s: no problem (%v), want %s", src, err, want)
			continue
		}

		p := problems[0]
		if got := fmt.Sprintf("%s:%d:%d %s [%s]", p.Path, p.Line, p.Column, p.Message, p.Suggestion); got != want {
			t.Errorf("%s:\ngot  %s\nwant %s", src, got, want)
		}
	}
}

// Problems come file by file, each one once, and the error says that they are in several files.
func TestExtendsProblemsOfAllFiles(t *testing.T) {
	t.Parallel()

	root := project(t, map[string]string{
		"base.json": `{ "a": 1 }`, "one.json": `{ "extends": "base.json", "b": 1 }`, "two.json": `{ "extends": "base.json", "files": 3 }`,
		"serenity.json": `{ "extends": ["one.json", "two.json", "no.json"], "issues": { "max": -1 } }`,
	})

	_, err := Read(filepath.Join(root, "serenity.json"))

	var got []string
	for _, p := range exception.Problems(err) {
		got = append(got, filepath.Base(p.Path)+" "+p.Key)
	}

	want := []string{"base.json a", "one.json b", "two.json files", "serenity.json extends[2]", "serenity.json issues.max"}
	if !slices.Equal(got, want) || !strings.HasPrefix(err.Error(), "5 problems in the config files\n") {
		t.Errorf("got  %q\nwant %q\n%v", got, want, err)
	}
}

func TestReadLinesOfAllFiles(t *testing.T) {
	t.Parallel()

	root := project(t, map[string]string{
		"serenity.json": "{\n\"files\": { \"exclude\": [\n\"a\",\n\"api/b\"], \"maxSize\": 1 },\n\"issues\": { \"max\": 3 },\n" +
			"\"linter\": { \"rules\": { \"use-const\": \"off\" }, \"overrides\": [{ \"files\": [\"c\"],\n\"rules\": { \"use-const\": \"warn\" } }] } }",
		"api/serenity.json": "{ \"extends\": \"../serenity.json\",\n\"files\": { \"exclude\": [\"d\"] }, \"issues\": { \"use\": false, \"max\": 5 },\n" +
			"\"linter\": { \"overrides\": [{ \"files\": [\"/e\"], \"rules\": { \"use-const\":\n\"off\" } }] } }",
	})

	_, lines, err := ReadLines(filepath.Join(root, "api", "serenity.json"))
	if err != nil {
		t.Fatal(err)
	}

	for key, want := range map[string]string{
		"extends": "api/serenity.json:1 ", "files.exclude": "api/serenity.json:2 ", "files.maxSize": "serenity.json:4 ", "issues.max": "serenity.json:5 ",
		"files.exclude[0]": "serenity.json:3 a", "files.exclude[1]": "serenity.json:4 api/b", "files.exclude[2]": "api/serenity.json:2 d",
		"linter.rules.use-const": "serenity.json:6 ", "linter.overrides[0].files[0]": "serenity.json:6 c", "linter.overrides[0].rules.use-const": "serenity.json:7 ",
		"linter.overrides[1].files[0]": "api/serenity.json:3 /e", "linter.overrides[1].rules.use-const": "api/serenity.json:3 ",
	} {
		at := lines[key]
		if got := fmt.Sprintf("%s:%d %s", Relative(root, at.File), at.Line, at.Glob); got != want {
			t.Errorf("%s: got %s, want %s", key, got, want)
		}
	}

	if at, ok := lines["files.exclude[3]"]; ok {
		t.Errorf("there is one more pattern, at %+v", at)
	}
}

// randomConfig returns a config with some of the keys, as the JSON package has it.
func randomConfig(r *rand.Rand) map[string]any {
	some := func(object map[string]any) map[string]any {
		maps.DeleteFunc(object, func(string, any) bool { return r.IntN(3) == 0 })
		return object
	}

	pick := func(values ...any) any { return values[r.IntN(len(values))] }
	set := func() map[string]any {
		return some(map[string]any{
			"max-params": some(map[string]any{"severity": pick("warn", "error"), "max": pick(3.0, 4.0), "fix": pick("none", "safe")}),
			"use-const":  some(map[string]any{"severity": pick("info", "error")}), "no-dot-imports": map[string]any{"use": false},
			"no-magic-numbers":      some(map[string]any{"allow": pick([]any{}, []any{1.0}), "severity": "info"}),
			"no-restricted-imports": map[string]any{"packages": pick([]any{"log"}, map[string]any{"a/...": "b"})},
		})
	}
	list := func(item func() any) []any {
		items := make([]any, r.IntN(3))
		for i := range items {
			items[i] = item()
		}

		return items
	}
	glob := func() any { return pick("a", "/b", "c/**", "d/e/", "*.go", "**/f/g") }

	return some(map[string]any{
		"$schema": pick("a", "b"),
		"linter": some(map[string]any{
			"preset": pick("none", "recommended", "strict"), "rules": set(),
			"overrides": list(func() any {
				return map[string]any{"files": []any{glob()}, "rules": map[string]any{"use-const": pick("off", "warn")}}
			}),
		}),
		"files":  some(map[string]any{"exclude": list(glob), "maxSize": pick(0.0, 5.0), "generated": pick("lint", "skip")}),
		"issues": some(map[string]any{"max": pick(0.0, 7.0), "failOn": pick("never", "info")}),
		"git":    some(map[string]any{"base": pick("main", "origin/dev")}),
	})
}

// merge returns what two configs say, the second one on top: an object key by key, and the lists that add up one
// after the other.
func merge(path string, under, over any) any {
	below, both := under.(map[string]any)
	above, isObject := over.(map[string]any)

	switch {
	case both && isObject && !strings.HasSuffix(path, ".packages"):
		merged := maps.Clone(below)
		for key, value := range above {
			if _, there := below[key]; there {
				value = merge(path+"."+key, below[key], value)
			}

			merged[key] = value
		}

		return merged
	case path == ".files.exclude" || path == ".linter.overrides":
		return append(slices.Clone(under.([]any)), over.([]any)...)
	default:
		return over
	}
}

// A config that extends others is the same as one with all that they say.
func TestExtendsIsLikeOneFile(t *testing.T) {
	t.Parallel()

	r := rand.New(rand.NewPCG(5, 6))
	root := t.TempDir()

	write := func(name string, config map[string]any) string {
		src, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}

		path := filepath.Join(root, name)
		writeConfig(t, path, string(src))

		return path
	}

	for range 1000 {
		a, b, c := randomConfig(r), randomConfig(r), randomConfig(r)
		one := merge("", merge("", a, b), c).(map[string]any)
		// The rest of the config does not have the schema of others.
		if delete(one, "$schema"); c["$schema"] != nil {
			one["$schema"] = c["$schema"]
		}

		want, err := Read(write("one.json", one))
		if err != nil {
			t.Fatal(err)
		}

		write("a.json", a)
		write("b.json", b)

		if c["extends"] = []any{"a.json", "b.json"}; r.IntN(2) == 0 { // one after the other, or each on the one before
			b["extends"], c["extends"] = "a.json", "b.json"
			write("b.json", b)
		}

		got, err := Read(write("c.json", c))
		if err != nil {
			t.Fatal(err)
		}

		if len(c) == 1 || len(c) == 2 && c["$schema"] != nil { // it is the other config itself
			want.Schema = got.Schema
		}

		if len(got.Files.Exclude)+len(want.Files.Exclude) == 0 {
			got.Files.Exclude, want.Files.Exclude = nil, nil
		}

		if len(got.Linter.Overrides)+len(want.Linter.Overrides) == 0 {
			got.Linter.Overrides, want.Linter.Overrides = nil, nil
		}

		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%v\n%v\n%v\ngot  %+v\nwant %+v", a, b, c, got, want)
		}
	}
}

// A reader returns for each config what reading it alone does, whatever it has read before, and reads a file that
// others extend only once.
func TestReaderReadsEachConfigAsIfAlone(t *testing.T) {
	t.Parallel()

	const trees = 400

	names := []string{
		"serenity.json", "base.json", "a/team.json", "a/serenity.json", "a/b/serenity.json", "c/d/base.json", "c/serenity.json", "c/d/serenity.json",
	}

	for seed := range uint64(trees) {
		r, files := rand.New(rand.NewPCG(seed, 8)), map[string]string{}
		r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })

		for i, name := range names {
			cfg := randomConfig(r)
			if r.IntN(2) == 0 {
				cfg = map[string]any{} // it only says what it extends
			}

			var bases []any

			for range min(i, r.IntN(3)) {
				base, err := filepath.Rel(filepath.Dir(name), names[r.IntN(i)])
				if err != nil {
					t.Fatal(err)
				}

				bases = append(bases, filepath.ToSlash(base))
			}

			if bases != nil {
				cfg["extends"] = bases
			}

			src, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}

			files[name] = string(src)
		}

		checkReader(t, project(t, files), names, files)
	}
}

func checkReader(t *testing.T, root string, names []string, files map[string]string) {
	t.Helper()

	reader, seen := NewReader(), map[string]*rules.Config{}

	for _, name := range names {
		path := filepath.Join(root, filepath.FromSlash(name))
		got, err := reader.Read(path)
		want, wantErr := Parse(path, []byte(files[name]))

		if fmt.Sprint(err) != fmt.Sprint(wantErr) {
			t.Fatalf("%s of %q: got the error %v, want %v", name, files, err, wantErr)
		}

		if seen[path] = got; got != nil {
			alike := *got
			alike.Schema = want.Schema // nothing uses it, and another file can be the same config

			if !reflect.DeepEqual(&alike, want) {
				t.Fatalf("%s of %q:\ngot  %+v\nwant %+v", name, files, alike, *want)
			}
		}
	}

	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}

	for path, before := range seen {
		if got, _ := reader.Read(path); got != before {
			t.Fatalf("%s of %q is another config the second time", path, files)
		}
	}
}

func TestFiles(t *testing.T) {
	t.Parallel()

	root := project(t, map[string]string{
		"a.json": `{ "extends": ["b.json", "no.json"] }`, "b.json": `{ "extends": "c.json", "bad": 1 }`, "c.json": `{`,
	})

	var got []string
	for _, path := range Files(filepath.Join(root, "a.json")) {
		got = append(got, Relative(root, path))
	}

	if want := []string{"c.json", "b.json", "a.json"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	if got := Files(filepath.Join(root, "no.json")); got != nil {
		t.Errorf("a file that is not there gives %q", got)
	}
}

// A new config only goes on top of one that others who have the code have, too.
func TestAbove(t *testing.T) {
	t.Parallel()

	root := project(t, map[string]string{
		"serenity.json": `{}`, "repository/.git/HEAD": "", "repository/api/a.go": "", "repository/web/serenity.jsonc": `{}`,
		"repository/web/v1/v2/a.go": "", "module/.git": "gitdir: x", "module/api/a.go": "", "free/api/a.go": "", "old/serenity.yaml": "", "old/api/a.go": "",
	})

	for folder, want := range map[string]string{
		"repository": "", "repository/api": "", "repository/web": "", "repository/web/v1": "repository/web/serenity.jsonc",
		"repository/web/v1/v2": "repository/web/serenity.jsonc", "module/api": "", "free/api": "serenity.json", "free": "serenity.json",
	} {
		got, err := Above(filepath.Join(root, folder))
		if got != "" {
			got = Relative(root, got)
		}

		if got != want || err != nil {
			t.Errorf("%s: got %q (%v), want %q", folder, got, err, want)
		}
	}

	if _, err := Above(filepath.Join(root, "old", "api")); err == nil {
		t.Error("a config in a format that is no longer read is not an error")
	}
}
