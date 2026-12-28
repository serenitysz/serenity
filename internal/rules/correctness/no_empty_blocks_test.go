package correctness

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

var noEmptyBlocks = []rules.Rule{{Check: NoEmptyBlocks}}

// parseBlock returns a runner over src and the last block in it.
func parseBlock(tb testing.TB, src string) (*rules.Runner, *ast.BlockStmt) {
	tb.Helper()

	fset := token.NewFileSet()
	// Another file first, so offsets and positions differ.
	fset.AddFile("other.go", -1, 1000)

	// No ParseComments: a read-only run skips them.
	file, err := parser.ParseFile(fset, "sample.go", src, parser.SkipObjectResolution)
	if err != nil {
		tb.Fatal(err)
	}

	var block *ast.BlockStmt

	ast.Inspect(file, func(n ast.Node) bool {
		if b, ok := n.(*ast.BlockStmt); ok {
			block = b
		}

		return true
	})

	return &rules.Runner{File: file, Src: []byte(src), Fset: fset, Issues: new([]rules.Issue)}, block
}

func TestNoEmptyBlocks(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want int
	}{
		{"empty", "package p\nfunc f() {}\n", 1},
		{"blank lines", "package p\nfunc f() {\n\n\t\n}\n", 1},
		{"blank lines, CRLF", "package p\r\nfunc f() {\r\n\r\n}\r\n", 1},
		{"line comment", "package p\nfunc f() {\n\t// nothing to do\n}\n", 0},
		{"line comment, CRLF", "package p\r\nfunc f() {\r\n\t// nothing to do\r\n}\r\n", 0},
		{"comment after the brace", "package p\nfunc f() { // nothing to do\n}\n", 0},
		{"block comment", "package p\nfunc f() { /* nothing to do */ }\n", 0},
		{"brace in the comment", "package p\nfunc f() { /* } */ }\n", 0},
		{"comment before the block", "package p\nfunc f() /* why */ {}\n", 1},
		{"comment after the block", "package p\nfunc f() {} // why\n", 1},
		{"byte order mark", "\ufeffpackage p\nfunc f() { /* why */ }\n", 0},
		{"line directive above, empty", "package p\n//line gen.y:900\nfunc f() {}\n", 1},
		{"line directive above, comment", "package p\n//line gen.y:900\nfunc f() { /* why */ }\n", 0},
		{"inner block", "package p\nfunc f() { // why\n\tfor {}\n}\n", 1},
		{"statement", "package p\nfunc f() { f() }\n", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner, block := parseBlock(t, tt.src)
			runner.Run(noEmptyBlocks, block)

			if got := len(*runner.Issues); got != tt.want {
				t.Fatalf("got %d issues, want %d", got, tt.want)
			}
		})
	}
}

// A block whose positions do not match the source is reported, never a crash.
func TestNoEmptyBlocks_PositionsOutsideTheSource(t *testing.T) {
	const src = "package p\nfunc f() { /* why */ }\n"

	runner, parsed := parseBlock(t, src)
	start := runner.File.FileStart
	end := start + token.Pos(len(src))

	for name, block := range map[string]*ast.BlockStmt{
		"no positions":     {},
		"no closing brace": {Lbrace: parsed.Lbrace},
		"reversed":         {Lbrace: parsed.Rbrace, Rbrace: parsed.Lbrace},
		"past the end":     {Lbrace: parsed.Lbrace, Rbrace: end},
		"another file":     {Lbrace: end + 5, Rbrace: end + 9},
		"not on braces":    {Lbrace: start, Rbrace: parsed.Rbrace},
	} {
		t.Run(name, func(t *testing.T) {
			*runner.Issues = nil
			runner.Run(noEmptyBlocks, block)

			if got := len(*runner.Issues); got != 1 {
				t.Fatalf("got %d issues, want 1", got)
			}
		})
	}

	t.Run("no source", func(t *testing.T) {
		*runner.Issues, runner.Src = nil, nil
		runner.Run(noEmptyBlocks, parsed)

		if got := len(*runner.Issues); got != 1 {
			t.Fatalf("got %d issues, want 1", got)
		}
	})
}

func BenchmarkNoEmptyBlocks(b *testing.B) {
	for name, src := range map[string]string{
		"empty":     "package p\nfunc f() {}\n",
		"comment":   "package p\nfunc f() {\n\t// nothing to do\n}\n",
		"statement": "package p\nfunc f() { f() }\n",
	} {
		b.Run(name, func(b *testing.B) {
			runner, block := parseBlock(b, src)
			issues := make([]rules.Issue, 0, 1)
			runner.Issues = &issues

			b.ReportAllocs()

			for b.Loop() {
				issues = issues[:0]
				runner.Run(noEmptyBlocks, block)
			}
		})
	}
}
