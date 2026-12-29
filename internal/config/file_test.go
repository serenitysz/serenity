package config

import (
	"path/filepath"
	"testing"

	"github.com/serenitysz/serenity/internal/version"
)

func TestSchemaNotice(t *testing.T) {
	t.Parallel()

	old, current := version.SchemaURL("1.8.0"), version.SchemaURL("1.9.3")
	notice := func(line, wanted string) string {
		return "The $schema of serenity.json is for Serenity 1.8.0. Change line " + line + " to:\n\n  \"$schema\": \"" +
			version.SchemaURL(wanted) + "\",\n"
	}

	for name, tt := range map[string]struct{ src, wanted, want string }{
		"older":        {"{\n\t\"$schema\": \"" + old + "\" }", "1.9.3", notice("2", "1.9.3")},
		"newer":        {"{ \"$schema\" :\n\"" + old + "\" }", "1.7.0", notice("1", "1.7.0")},
		"not valid":    {"{\n\n\"linter\": 1, \"$schema\": \"" + old + "\"", "1.9.3", notice("3", "1.9.3")},
		"same":         {`{ "$schema": "` + current + `" }`, "1.9.3", ""},
		"newest":       {`{ "$schema": "` + version.SchemaURL("") + `" }`, "1.9.3", ""},
		"another site": {`{ "$schema": "https://example.com/v1.8.0/schema.json" }`, "1.9.3", ""},
		"none":         {`{}`, "1.9.3", ""},
		"in a comment": {`{} // "$schema": "` + old + `"`, "1.9.3", ""},
		"no release":   {`{ "$schema": "` + old + `" }`, "", ""},
	} {
		path := filepath.Join(t.TempDir(), "serenity.json")
		writeConfig(t, path, tt.src)

		if got := SchemaNotice(path, tt.wanted); got != tt.want {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}

	if got := SchemaNotice(filepath.Join(t.TempDir(), "no.json"), "1.9.3"); got != "" {
		t.Errorf("without a file: got %q", got)
	}
}

func TestReadLines(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "serenity.json")
	writeConfig(t, path, `{
	// A comment.
	"files": {
		"exclude": ["a", "b",
			"c"],
	},
	"linter": { "overrides": [
		{ "files": ["a"], "rules": {
			"use-const": "off" } },
	] } }`)

	_, lines, err := ReadLines(path)
	if err != nil {
		t.Fatal(err)
	}

	for key, want := range map[string]int{
		"files": 3, "files.exclude": 4, "files.exclude[0]": 4, "files.exclude[1]": 4, "files.exclude[2]": 5, "linter.overrides": 7,
		"linter.overrides[0]": 8, "linter.overrides[0].rules": 8, "linter.overrides[0].rules.use-const": 9, "issues": 0,
	} {
		if got := lines[key]; got.Line != want || want > 0 && got.File != path {
			t.Errorf("%s: got %+v, want line %d", key, got, want)
		}
	}
}
