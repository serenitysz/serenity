package flow_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
)

// The type checker knows which functions end without a return: it reports those that should have one. What
// flow says of random ones has to be the same.
func TestAgreesWithTheTypeChecker(t *testing.T) {
	t.Parallel()

	const functions = 5000

	w := writer{Rand: rand.New(rand.NewPCG(1, 2))}
	w.WriteString("package p\n")

	for i := range functions {
		params := "x bool, c chan int"
		if i%8 == 0 {
			params += ", panic func(int)" // which is another one than Go has
		}

		fmt.Fprintf(&w, "func f%d(%s) int {\n", i, params)
		w.list(3, "", "")
		w.WriteString("}\n")
	}

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, "a.go", w.String(), parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}

	missing := map[token.Pos]bool{}
	config := types.Config{Error: func(err error) {
		if e := err.(types.Error); e.Msg == "missing return" {
			missing[e.Pos] = true
		}
	}}
	_, _ = config.Check("p", fset, []*ast.File{file}, nil) // some labels are not used

	if n := len(missing); n < functions/4 || n > functions*3/4 {
		t.Errorf("%d of %d functions do not end", n, functions)
	}

	for _, decl := range file.Decls {
		body := decl.(*ast.FuncDecl).Body
		runner := &rules.Runner{File: file, Fset: fset, Stack: []ast.Node{file, decl, body}}
		end := flow.OfList(runner, body.List)

		if got, want := end != flow.None && end.Known(), !missing[body.Rbrace]; got != want {
			src := w.String()[body.Pos()-file.FileStart : body.End()-file.FileStart]
			t.Fatalf("got the end %d, but the type checker says %t of\n%s", end, want, src)
		}
	}
}

// writer writes random statements.
type writer struct {
	strings.Builder
	*rand.Rand
	labels int
}

// list writes statements that nest up to a depth. leave has the branches that can be there, and label is that
// of the statement around, or "".
func (w *writer) list(depth int, leave, label string) {
	for range w.IntN(3) {
		w.statement(depth, leave, label)
	}
}

func (w *writer) statement(depth int, leave, label string) {
	simple := []string{"return 0", "return 0", "panic(0)", "x = !x", "goto end"}
	if w.IntN(4) == 0 {
		simple = []string{"return 0;;", "panic(0);;", "(panic((0)))", "(panic)(0)", ";"}
	}

	if leave != "" {
		simple = append(simple, strings.Split(leave, ",")...)
	}

	if label != "" {
		simple = append(simple, "break "+label)
	}

	if depth--; depth < 0 || w.IntN(3) == 0 {
		w.WriteString(simple[w.IntN(len(simple))] + "\n")
		return
	}

	// break is about the closest loop, switch or select, and continue about the closest loop.
	inner := "break"
	if strings.Contains(leave, "continue") {
		inner = "break,continue"
	}

	if w.IntN(3) == 0 {
		w.labels++
		label = fmt.Sprintf("l%d", w.labels)
		w.WriteString(label + ":\n")
	}

	switch w.IntN(6) {
	case 0:
		w.WriteString("{\n")
		w.list(depth, leave, "")
	case 1:
		w.WriteString("if x {\n")
		w.list(depth, leave, "")

		if w.IntN(4) > 0 {
			w.WriteString("} else {\n")
			w.list(depth, leave, "")
		}
	case 2:
		w.WriteString([]string{"for {\n", "for {\n", "for x {\n", "for range c {\n"}[w.IntN(4)])
		w.list(depth, "break,continue", label)
	case 3:
		w.WriteString("select {\n")

		for range w.IntN(3) {
			w.WriteString("case <-c:\n")
			w.list(depth, inner, label)
		}
	default:
		w.WriteString([]string{"switch {\n", "switch any(x).(type) {\n"}[w.IntN(2)])
		w.clauses(depth, inner, label)
	}

	w.WriteString("}\n")
}

func (w *writer) clauses(depth int, leave, label string) {
	typed := strings.HasSuffix(w.String(), "(type) {\n")
	clauses := []string{"case x:\n", "case !x:\n", "default:\n"}

	if typed {
		clauses = []string{"case int:\n", "case bool:\n", "default:\n"}
	}

	for _, i := range w.Perm(len(clauses))[:w.IntN(len(clauses)+1)] {
		w.WriteString(clauses[i])
		w.list(depth, leave, label)
	}

	if !typed && w.IntN(3) == 0 {
		w.WriteString("case x == !x:\n")
		w.list(depth, leave, label)
		w.WriteString("fallthrough\ncase x == x:\n")
		w.list(depth, leave, label)
	}
}
