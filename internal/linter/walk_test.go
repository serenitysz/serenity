package linter

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// declares reports whether parent gives the name id to something, which ActiveRules.Name is about.
func declares(parent ast.Node, id *ast.Ident) bool {
	if id.Name == "_" || id.Name == "." {
		return false
	}

	switch p := parent.(type) {
	case *ast.FuncDecl, *ast.Field, *ast.ValueSpec, *ast.TypeSpec, *ast.ImportSpec:
		names := reflect.Indirect(reflect.ValueOf(p))
		if list := names.FieldByName("Names"); list.IsValid() {
			return slices.Contains(list.Interface().([]*ast.Ident), id)
		}

		return names.FieldByName("Name").Interface() == any(id)
	case *ast.AssignStmt:
		return p.Tok == token.DEFINE && slices.Contains(p.Lhs, ast.Expr(id))
	case *ast.RangeStmt:
		return p.Tok == token.DEFINE && (p.Key == id || p.Value == id)
	default:
		return false
	}
}

// inspectVisits is what runFile must do, written with ast.Inspect and no shortcut: the visits of each
// list of rules.
func inspectVisits(file *ast.File) map[string][]ruleVisit {
	visits := map[string][]ruleVisit{}

	var stack []ast.Node

	lists := reflect.TypeFor[ActiveRules]()

	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			for _, id := range unusedNames(stack[len(stack)-1]) {
				visits["Unused"] = append(visits["Unused"], visitAt(append(stack, id)))
			}

			switch stack[len(stack)-1].(type) {
			case *ast.FuncDecl:
				visits["FuncEnd"] = append(visits["FuncEnd"], visitAt(stack))
			case *ast.File:
				visits["FileEnd"] = append(visits["FileEnd"], visitAt(stack))
			}

			stack = stack[:len(stack)-1]

			return true
		}

		stack = append(stack, n)
		v := visitAt(stack)

		list := reflect.TypeOf(n).Elem().Name()
		if id, ok := n.(*ast.Ident); ok && declares(v.parent, id) {
			list = "Name"
		}

		if _, ok := lists.FieldByName(list); ok {
			visits[list] = append(visits[list], v)
		}

		return true
	})

	return visits
}

// visitAt returns the visit of the last node of stack.
func visitAt(stack []ast.Node) ruleVisit {
	v := ruleVisit{node: stack[len(stack)-1], stack: slices.Clone(stack)}
	if len(stack) > 1 {
		v.parent = stack[len(stack)-2]
	}

	for _, above := range stack {
		switch a := above.(type) {
		case *ast.FuncDecl:
			v.fn, v.loopDepth = functionContext(a.Name.Name, a.Type), 0
		case *ast.FuncLit:
			v.fn, v.loopDepth = functionContext("anonymous", a.Type), 0
		case *ast.ForStmt, *ast.RangeStmt:
			v.loopDepth++
		case *ast.GenDecl:
			if a.Tok == token.CONST {
				v.constDepth++
			}
		}
	}

	return v
}

// unusedNames returns the receiver and the parameters that the body of a function does not use, by the
// objects that the parser gives to names.
func unusedNames(node ast.Node) (unused []*ast.Ident) {
	var (
		lists []*ast.Field
		body  *ast.BlockStmt
	)

	switch fn := node.(type) {
	case *ast.FuncDecl:
		if lists, body = fn.Type.Params.List, fn.Body; fn.Recv != nil {
			lists = slices.Concat(fn.Recv.List, lists)
		}
	case *ast.FuncLit:
		lists, body = fn.Type.Params.List, fn.Body
	}

	if body == nil {
		return nil
	}

	for _, field := range lists {
		for _, id := range field.Names {
			if id.Name != "_" && !uses(body, id) {
				unused = append(unused, id)
			}
		}
	}

	return unused
}

// uses reports whether a body has a parameter before a := there gives it another value.
func uses(body *ast.BlockStmt, param *ast.Ident) (used bool) {
	is := func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		used = used || ok && id.Obj == param.Obj

		return !used
	}

	for _, stmt := range body.List {
		for {
			label, ok := stmt.(*ast.LabeledStmt)
			if !ok {
				break
			}

			stmt = label.Stmt
		}

		assign, ok := stmt.(*ast.AssignStmt)
		if !ok || assign.Tok != token.DEFINE {
			ast.Inspect(stmt, is)
			continue
		}

		again := false

		for _, expr := range assign.Lhs {
			id, ok := expr.(*ast.Ident)
			again = again || ok && id.Obj == param.Obj
		}

		for _, expr := range assign.Rhs {
			ast.Inspect(expr, is)
		}

		if again {
			break
		}
	}

	return used
}

// TestWalkMatchesInspect compares the walk with ast.Inspect: the nodes, their order, their
// ancestors and the state the rules read. The parser's own tests have the rarest syntax.
func TestWalkMatchesInspect(t *testing.T) {
	src := filepath.Join(build.Default.GOROOT, "src")
	files := 0

	for _, dir := range []string{
		"go/parser", "go/parser/testdata/resolution", "go/printer/testdata", "go/types", "internal/types/testdata/fixedbugs",
		"internal/types/testdata/check", "net/http", "os", "reflect", "runtime", "slices",
	} {
		entries, err := os.ReadDir(filepath.Join(src, filepath.FromSlash(dir)))
		if err != nil {
			t.Logf("skipped: %v", err)
			continue
		}

		for _, entry := range entries {
			path := filepath.Join(src, filepath.FromSlash(dir), entry.Name())
			if entry.IsDir() || !strings.HasSuffix(path, ".go") {
				continue
			}

			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
			if err != nil {
				continue // the linter does not walk it either
			}

			visits, active := recordingRules()
			(&Linter{}).runFile(&rules.Runner{File: file, Issues: new([]rules.Issue)}, file, active)

			all := inspectVisits(file)

			// Without rules for the other nodes the walk still knows which names something hides.
			alone, some := recordingRules()
			(&Linter{}).runFile(&rules.Runner{File: file, Issues: new([]rules.Issue)}, file, &ActiveRules{Unused: some.Unused})

			if got, want := *alone["Unused"], *visits["Unused"]; !slices.EqualFunc(got, want, func(a, b ruleVisit) bool { return a.node == b.node }) {
				t.Fatalf("%s: %d unused names without other rules, want %d", path, len(got), len(want))
			}

			for list, got := range visits {
				want := all[list]
				if len(*got) != len(want) {
					t.Fatalf("%s: %d visits for %s, want %d", path, len(*got), list, len(want))
				}

				for i, got := range *got {
					w := want[i]
					if got.node != w.node || got.parent != w.parent || !slices.Equal(got.stack, w.stack) ||
						got.loopDepth != w.loopDepth || got.constDepth != w.constDepth || !reflect.DeepEqual(got.fn, w.fn) {
						t.Fatalf("%s: visit %d for %s is\n%+v, want\n%+v", path, i, list, got, w)
					}
				}
			}

			files++
		}
	}

	if files < 100 {
		t.Skipf("only %d files of the standard library found", files)
	}
}

func TestFindSource(t *testing.T) {
	sources := Sources{{Path: "a.go"}, {Path: "c.go"}}
	if got := sources.Find("c.go"); got != &sources[1] || sources.Find("b.go") != nil {
		t.Fatal("found a file that is not there")
	}
}
