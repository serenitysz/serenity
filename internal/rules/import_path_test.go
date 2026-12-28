package rules

import (
	"go/ast"
	"strconv"
	"testing"
)

func TestImportPath(t *testing.T) {
	t.Parallel()

	for lit, want := range map[string]string{
		`"fmt"`:         "fmt",
		"`fmt`":         "fmt",
		`"a.b/c-d/v2"`:  "a.b/c-d/v2",
		`"f\x6dt"`:      "fmt",
		"`a\\b`":        `a\b`,
		`""`:            "",
		`"`:             "",
		`"unterminated`: "",
		"`mismatched\"": "",
		``:              "",
	} {
		if got := ImportPath(&ast.ImportSpec{Path: &ast.BasicLit{Value: lit}}); got != want {
			t.Errorf("ImportPath(%s) = %q, want %q", lit, got, want)
		}
	}
}

func TestImportName(t *testing.T) {
	t.Parallel()

	for path, want := range map[string]string{
		"fmt": "fmt", "net/http": "http", "math/rand/v2": "rand", "a.b/yaml": "yaml", "a.b/yaml/v2": "yaml", "a.b/yaml/v10": "yaml",
		"a.b/yaml.v3": "yaml", "a.b/go-yaml": "yaml", "a.b/go-yaml/v4": "yaml", "a.b/c-d": "c-d", "a.b/yaml/v1": "v1", "a.b/yaml/v2beta1": "v2beta1",
		"v2": "v2", "a.b/v": "v", "a.b/yaml/": "", "": "", "a.b/go-": "",
		"a.b/openai-go": "openai", "a.b/openai-go/v3": "openai", "a.b/nats.go": "nats", "a.b/go": "go", "a.b/go-go": "go", "a.b/-go": "",
	} {
		spec := &ast.ImportSpec{Path: &ast.BasicLit{Value: strconv.Quote(path)}}
		if got := ImportName(spec); got != want {
			t.Errorf("ImportName(%q) = %q, want %q", path, got, want)
		}

		if spec.Name = ast.NewIdent("other"); ImportName(spec) != "other" {
			t.Errorf("ImportName(other %q) is another one", path)
		}
	}
}

func TestLastName(t *testing.T) {
	t.Parallel()

	for path, want := range map[string]struct {
		name      string
		versioned bool
	}{
		"fmt": {"fmt", false}, "a.b/yaml": {"yaml", false}, "a.b/yaml/v2": {"yaml", true}, "a.b/yaml/v11": {"yaml", true},
		"a.b/yaml/v0": {"v0", false}, "a.b/yaml/v1": {"v1", false}, "a.b/yaml/v02": {"v02", false}, "a.b/yaml/v2.1": {"v2.1", false},
		"a.b/yaml.v2": {"yaml.v2", false}, "v2": {"v2", false}, "/v2": {"", true}, "": {"", false},
	} {
		if name, versioned := LastName(path); name != want.name || versioned != want.versioned {
			t.Errorf("LastName(%q) = %q, %v, want %q, %v", path, name, versioned, want.name, want.versioned)
		}
	}
}

// The path itself is the closest, and then the longest pattern that has it.
func TestClosestImport(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		path     string
		patterns []string
		want     string
	}{
		{"log", nil, ""},
		{"log", []string{"log"}, "log"},
		{"log", []string{"log/..."}, "log/..."},
		{"log", []string{"log/slog", "lo", "logs", "a/log", "log/slog/..."}, ""},
		{"log/slog", []string{"log", "log/..."}, "log/..."},
		{"log/slog", []string{"log/...", "log/slog"}, "log/slog"},
		{"log/slog", []string{"...", "std", "log/..."}, "log/..."},
		{"log/slog/internal", []string{"log/slog/...", "log/.../internal", "log/..."}, "log/.../internal"},
		{"a/x/b/y/c", []string{"a/.../b/.../c"}, "a/.../b/.../c"},
		{"a/b/c", []string{"a/.../b/.../c"}, "a/.../b/.../c"},
		{"a/x/b", []string{"a/.../b/.../c", ".../a/b", "a/b/..."}, ""},
		{"b", []string{".../b"}, ".../b"},
		{"a/a/b", []string{".../a/b"}, ".../a/b"},

		// Of two with the same length, the one with a name instead of dots.
		{"a/b/c/d", []string{"a/.../d", "a/b/..."}, "a/b/..."},
		{"a/b/c/d", []string{"a/b/...", "a/.../d"}, "a/b/..."},

		{"net/http", []string{"std"}, "std"},
		{"C", []string{"std"}, "std"},
		{"example.com/std", []string{"std"}, ""},
		{"example/a.b", []string{"std"}, "std"},
		{"example.com/net", []string{".../std", "std"}, ""},
	} {
		if got := ClosestImport(tt.patterns, tt.path); got != tt.want {
			t.Errorf("ClosestImport(%q, %q) = %q, want %q", tt.patterns, tt.path, got, tt.want)
		}
	}
}
