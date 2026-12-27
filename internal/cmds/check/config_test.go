package check

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
)

// What the config excludes is not checked, however the command line names it.
func TestRunFollowsFilesSettings(t *testing.T) {
	const rule = `"linter":{"preset":"none","rules":{"no-magic-numbers":"warn"}}`

	files := []string{"a.go", "gen/b.go", "gen/deep/c.go", "sub/gen.go", "sub/d.pb.go"}

	for name, tt := range map[string]struct {
		config string
		args   []string
		want   []string
	}{
		"nothing":        {`{` + rule + `}`, []string{"."}, []string{"a.go", "gen/b.go", "gen/deep/c.go", "sub/d.pb.go", "sub/gen.go"}},
		"folder":         {`{"files":{"exclude":["gen/"]},` + rule + `}`, []string{"."}, []string{"a.go", "sub/d.pb.go", "sub/gen.go"}},
		"name":           {`{"files":{"exclude":["gen","*.pb.go"]},` + rule + `}`, []string{"."}, []string{"a.go", "sub/gen.go"}},
		"all below":      {`{"files":{"exclude":["gen/**"]},` + rule + `}`, []string{"."}, []string{"a.go", "sub/d.pb.go", "sub/gen.go"}},
		"files below":    {`{"files":{"exclude":["gen/*.go"]},` + rule + `}`, []string{"."}, []string{"a.go", "gen/deep/c.go", "sub/d.pb.go", "sub/gen.go"}},
		"named file":     {`{"files":{"exclude":["gen"]},` + rule + `}`, []string{"gen/b.go", "a.go"}, []string{"a.go"}},
		"named folder":   {`{"files":{"exclude":["gen"]},` + rule + `}`, []string{"gen/deep", "sub"}, []string{"sub/d.pb.go", "sub/gen.go"}},
		"size":           {`{"files":{"maxSize":10},` + rule + `}`, []string{"."}, nil},
		"size, no limit": {`{"files":{"maxSize":0,"exclude":["gen","sub"]},` + rule + `}`, []string{"."}, []string{"a.go"}},
		"linter off":     {`{"linter":{"use":false}}`, []string{"."}, nil},
	} {
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "serenity.json"), tt.config)

		for _, file := range files {
			writeFile(t, filepath.Join(dir, filepath.FromSlash(file)), "package a\n\nfunc F(n int) int { return n * 41 }\n")
		}

		stdout, stderr, err := runCheck(t, dir, &CheckOptions{Formats: []string{"concise"}}, tt.args...)
		if code := exception.ExitCode(err); code > exception.ExitIssues {
			t.Fatalf("%s: %v", name, err)
		}

		var got []string

		for line := range strings.Lines(stdout) {
			file, _, _ := strings.Cut(line, ":")
			got = append(got, file)
		}

		if strings.Join(got, " ") != strings.Join(tt.want, " ") {
			t.Errorf("%s: checked %q, want %q", name, got, tt.want)
		}

		if off := strings.Contains(stderr, "linter.use to false"); off != (name == "linter off") {
			t.Errorf("%s: stderr is %q", name, stderr)
		}
	}
}

func TestJSONErrorListsConfigProblems(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.go"), "package a\n")
	writeFile(t, filepath.Join(dir, "serenity.json"), "{\n\"issues\": {\"failOn\": \"warning\"},\n\"gti\": {}}")

	stdout, _, err := runCheck(t, dir, &CheckOptions{Formats: []string{"json"}})
	if exception.ExitCode(err) != exception.ExitUsage {
		t.Fatalf("got %v", err)
	}

	var doc struct {
		Error struct {
			Kind, Message string
			Problems      []exception.Problem
		}
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v in %s", err, stdout)
	}

	if doc.Error.Kind != "config" || doc.Error.Message != "2 problems in the config file" || len(doc.Error.Problems) != 2 {
		t.Fatalf("got %+v", doc.Error)
	}

	want := exception.Problem{
		Path: "serenity.json", Line: 2, Column: 22, Key: "issues.failOn",
		Message: `unknown value "warning" for issues.failOn; did you mean "warn"?`, Suggestion: "warn",
	}
	if doc.Error.Problems[0] != want {
		t.Errorf("got %+v, want %+v", doc.Error.Problems[0], want)
	}
}

func TestWriteUsageError(t *testing.T) {
	err := exception.CommandError("unknown flag --nope")

	for _, tt := range []struct {
		env     string
		formats []string
		want    string
	}{
		{"", nil, ""},
		{"json", nil, `"kind":"usage"`},
		{"json", []string{"concise"}, ""},
		{"", []string{"github", "sarif=a.sarif,json"}, `"message":"unknown flag --nope"`},
		{"", []string{" JSON "}, `"kind":"usage"`},
		{"", []string{"sarif"}, `"runs"`},
		{"", []string{"jsn"}, ""},
	} {
		t.Setenv(formatEnv, tt.env)

		var out strings.Builder

		WriteUsageError(&out, tt.formats, err)

		if tt.want == "" && out.Len() > 0 || !strings.Contains(out.String(), tt.want) {
			t.Errorf("%q, %q: got %q, want %q", tt.env, tt.formats, out.String(), tt.want)
		}
	}
}
