package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
)

func TestBlankComments(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ name, src, want string }{
		{"plain", `{"a": [1, 2]}`, `{"a": [1, 2]}`},
		{"line comment", "{ // é\n\"a\": 1}", "{      \n\"a\": 1}"},
		{"line comment, CRLF", "{ // a\r\n}", "{     \r\n}"},
		{"comment at the end", "{}// a", "{}    "},
		{"block comment", "{/* a\n b */\"a\": 1}", "{    \n     \"a\": 1}"},
		{"empty comments", "{/**/}//", "{    }  "},
		{"stars and slashes", "{/***/ /*//*/}", "{            }"},
		{"in strings", `{"a//b": "/* c */", "d\\": "\"//"}`, `{"a//b": "/* c */", "d\\": "\"//"}`},
		{"trailing commas", `{"a": [1, {"b": 2,},],}`, `{"a": [1, {"b": 2 } ] }`},
		{"comma, comment, end", "[1, // a\n]", "[1      \n]"},
		{"comma in a string", `["a,"]`, `["a,"]`},
		{"byte order mark", "\ufeff{}", "   {}"},
		// Not JSON with comments either: left for the decoder to reject.
		{"only a comma", `[,]`, `[,]`},
		{"two commas", `[1,,]`, `[1,,]`},
		{"comma after a colon", `{"a":,}`, `{"a":,}`},
		{"unclosed comment", `{} /* a`, `{} /* a`},
		{"unclosed string", `{"a // b`, `{"a // b`},
		{"lone slash", `{} / a`, `{} / a`},
		{"empty", ``, ``},
	} {
		got := []byte(tt.src)
		blankComments(got)

		if string(got) != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func FuzzBlankComments(f *testing.F) {
	for _, src := range []string{`{"a": [1, 2,], /* b */ "c": "//"} // d`, "[1,,]", "/*", `"\`, "\ufeff[]"} {
		f.Add([]byte(src))
	}

	f.Fuzz(func(t *testing.T, src []byte) {
		got := append([]byte(nil), src...)
		blankComments(got)

		if len(got) != len(src) || strings.Count(string(got), "\n") != strings.Count(string(src), "\n") {
			t.Fatalf("offsets moved: %q became %q", src, got)
		}

		if json.Valid(src) && string(got) != string(src) {
			t.Fatalf("valid JSON changed: %q became %q", src, got)
		}
	})
}

func TestReadNamesThePositionOfAnError(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ src, want string }{
		"syntax":            {"{\n\t// a comment\n\t\"linter\": nope\n}", ":3:13: "},
		"after a comment":   {"{ /* one\n two */ \"linter\" 1}", ":2:18: "},
		"unclosed comment":  {"{}\n/* a", ":2:"},
		"two commas":        {"{\"linter\": {},,}", ":1:15: "},
		"value of the type": {"{\n\"linter\": {\n\"use\": \"yes\"}}", ":3:"},
	} {
		path := filepath.Join(t.TempDir(), "serenity.jsonc")
		writeConfig(t, path, tt.src)

		_, err := Read(path)
		if exception.ExitCode(err) != exception.ExitUsage || !strings.Contains(err.Error(), filepath.ToSlash(path)+tt.want) {
			t.Errorf("%s: got %v, want position %s", name, err, tt.want)
		}
	}
}

func writeConfig(t *testing.T, path, src string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScan(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		files   []string
		want    string
		wantErr string
	}{
		"none":              {},
		"json":              {files: []string{"serenity.json"}, want: "serenity.json"},
		"jsonc":             {files: []string{"serenity.jsonc"}, want: "serenity.jsonc"},
		"in the parent":     {files: []string{"../serenity.jsonc"}, want: "../serenity.jsonc"},
		"closest first":     {files: []string{"serenity.json", "../serenity.jsonc"}, want: "serenity.json"},
		"both":              {files: []string{"serenity.json", "serenity.jsonc"}, wantErr: "found both"},
		"yaml":              {files: []string{"serenity.yaml"}, wantErr: "serenity.yaml"},
		"yml in the parent": {files: []string{"../serenity.yml"}, wantErr: "serenity.yml"},
		"toml next to json": {files: []string{"serenity.json", "serenity.toml"}, wantErr: "serenity.toml"},
		"toml above json":   {files: []string{"serenity.json", "../serenity.toml"}, want: "serenity.json"},
	} {
		dir := filepath.Join(t.TempDir(), "sub")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}

		for _, file := range tt.files {
			writeConfig(t, filepath.Join(dir, file), "{}")
		}

		want := tt.want
		if want != "" {
			want = filepath.Join(dir, want)
		}

		got, err := Scan(dir)

		switch {
		case tt.wantErr == "" && (err != nil || got != want):
			t.Errorf("%s: got %q, %v, want %q", name, got, err, want)
		case tt.wantErr != "" && (exception.ExitCode(err) != exception.ExitUsage ||
			!strings.Contains(err.Error(), tt.wantErr) || exception.Hint(err) == ""):
			t.Errorf("%s: got %q, %v, want an error with %q and a hint", name, got, err, tt.wantErr)
		}
	}
}

func TestReadRejectsOtherFormats(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"custom.yaml", "custom.YML", "custom.toml", "custom.txt", "custom"} {
		path := filepath.Join(t.TempDir(), name)
		writeConfig(t, path, "{}")

		_, err := Read(path)
		if exception.ExitCode(err) != exception.ExitUsage || !strings.Contains(exception.Hint(err), "serenity.json") {
			t.Errorf("%s: got %v (hint %q)", name, err, exception.Hint(err))
		}
	}
}

func TestCreateRoundTrips(t *testing.T) {
	t.Parallel()

	for _, preset := range []Preset{Recommended, Strict} {
		for _, autofix := range []bool{false, true} {
			path := filepath.Join(t.TempDir(), "serenity.jsonc")
			if err := Create(path, preset, autofix); err != nil {
				t.Fatal(err)
			}

			cfg, err := Read(path)
			if err != nil {
				t.Fatal(err)
			}

			if cfg.Schema == "" || cfg.ShouldAutofix() != autofix || *cfg.Linter.Rules.UseRecommended != (preset == Recommended) {
				t.Errorf("preset %d, autofix %t: got %+v", preset, autofix, cfg)
			}
		}
	}

	if err := Create(filepath.Join(t.TempDir(), "serenity.toml"), Strict, false); err == nil {
		t.Fatal("wrote a config in a format that is not read")
	}
}
