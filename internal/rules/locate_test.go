package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"strings"
	"testing"
)

func TestReportLocatesLikeTheFileSet(t *testing.T) {
	t.Parallel()

	src := "package a\n\n//line other.go:90\nvar x = 1\n\n\nvar (\n\ty = 2\n\tz = 3\n)\n" + strings.Repeat("//\n\n", 40) + "// end"

	fset := token.NewFileSet()

	other, err := parser.ParseFile(fset, "other.go", "package a\nvar w = 1\n", 0)
	if err != nil {
		t.Fatal(err)
	}

	file, err := parser.ParseFile(fset, "a.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}

	var issues []Issue

	runner := Runner{File: file, Fset: fset, Issues: &issues}
	positions := []token.Pos{other.Package, other.End()}

	for offset := range len(src) + 1 {
		positions = append(positions, file.FileStart+token.Pos(offset))
	}

	report := func(pos token.Pos) {
		runner.Run([]Rule{{Check: func(r *Runner, _ ast.Node) { r.Report(pos, Issue{}) }}}, file)
	}
	rng := rand.New(rand.NewPCG(1, 2))

	for range 2000 {
		pos := positions[rng.IntN(len(positions))]
		report(pos)

		got, want := issues[len(issues)-1], fset.PositionFor(pos, false)
		if got.Path != want.Filename || int(got.Line) != want.Line || int(got.Column) != want.Column {
			t.Fatalf("position %d: got %s:%d:%d, want %v", pos, got.Path, got.Line, got.Column, want)
		}
	}

	ast.Inspect(file, func(n ast.Node) bool {
		if n != nil {
			want := fset.PositionFor(n.End(), false).Line - fset.PositionFor(n.Pos(), false).Line + 1
			if got := runner.Lines(n); got != want {
				t.Errorf("%T at %d: got %d lines, want %d", n, n.Pos(), got, want)
			}
		}

		return true
	})

	report(token.NoPos)

	if got := issues[len(issues)-1]; got.Path != "" || got.Line != 0 {
		t.Errorf("no position: got %s:%d", got.Path, got.Line)
	}
}
