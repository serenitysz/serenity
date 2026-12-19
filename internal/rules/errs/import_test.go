package errs

import (
	"bytes"
	"go/format"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

func ensureImportResult(t *testing.T, src string) string {
	t.Helper()

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	runner := &rules.Runner{File: file, Fset: fset}

	if name := ensureImport(runner, "fmt"); name != "fmt" {
		t.Fatalf("ensureImport returned %q", name)
	}

	// A second call must reuse the pending import, not add another.
	if name := ensureImport(runner, "fmt"); name != "fmt" {
		t.Fatalf("second ensureImport returned %q", name)
	}

	runner.FinishWalk()

	var buf bytes.Buffer
	if err := format.Node(&buf, fset, file); err != nil {
		t.Fatalf("format: %v", err)
	}

	out := buf.String()
	if strings.Count(out, `"fmt"`) != 1 {
		t.Fatalf("expected exactly one fmt import:\n%s", out)
	}

	if _, err := parser.ParseFile(token.NewFileSet(), "x.go", out, 0); err != nil {
		t.Fatalf("result does not parse: %v\n%s", err, out)
	}

	return out
}

func TestEnsureImportJoinsExistingImportDecl(t *testing.T) {
	t.Parallel()

	out := ensureImportResult(t, "package x\n\nimport \"os\"\n\nvar _ = os.Args\n")
	if !strings.Contains(out, "import (\n\t\"os\"\n\t\"fmt\"\n)") {
		t.Fatalf("expected fmt in the existing import group:\n%s", out)
	}
}

func TestEnsureImportAddsDeclWithoutImports(t *testing.T) {
	t.Parallel()

	out := ensureImportResult(t, "package x\n\nfunc F() {}\n")
	if !strings.HasPrefix(out, "package x\n\nimport \"fmt\"\n") {
		t.Fatalf("expected a new import declaration after the package clause:\n%s", out)
	}
}

// import "C" carries the cgo preamble and must stay a declaration of its own.
func TestEnsureImportLeavesCgoImportAlone(t *testing.T) {
	t.Parallel()

	src := "package x\n\n// #include <stdio.h>\nimport \"C\"\n\nfunc F() {}\n"
	out := ensureImportResult(t, src)

	if !strings.Contains(out, "// #include <stdio.h>\nimport \"C\"\n") {
		t.Fatalf("cgo import lost its preamble or was grouped:\n%s", out)
	}

	if strings.Contains(out, "import (\n\t\"C\"") {
		t.Fatalf("fmt was grouped with import \"C\":\n%s", out)
	}
}
