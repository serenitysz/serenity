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
