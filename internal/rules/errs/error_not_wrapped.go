package errs

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

type ErrorNotWrappedRule struct {
	Severity rules.Severity
}

func (r *ErrorNotWrappedRule) Name() string {
	return "error-not-wrapped"
}

func (r *ErrorNotWrappedRule) Targets() []ast.Node {
	return []ast.Node{(*ast.ReturnStmt)(nil)}
}

// Run flags `return err` in a function whose only result is error. It needs no type
// information: such a return compiles only when err is assignable to error, so wrapping it in
// fmt.Errorf always type-checks. An error that the function made or already wrapped needs none.
//
// The fix needs --unsafe. Wrapping changes the error's identity, so a caller comparing it
// with == (io.EOF is the classic case) behaves differently. It is offered only where the
// value is known not to be nil, directly inside `if err != nil { ... }`, since
// fmt.Errorf("%w", nil) is not nil.
func (r *ErrorNotWrappedRule) Run(runner *rules.Runner, node ast.Node) {
	fn := runner.CurrentFunc
	if fn == nil || !fn.ReturnsOnlyError {
		return
	}

	ret := node.(*ast.ReturnStmt)
	if len(ret.Results) != 1 {
		return
	}

	ident, ok := ret.Results[0].(*ast.Ident)
	if !ok || ident.Name == "_" || ident.Name == "nil" || isSentinelName(ident.Name) {
		return
	}

	if runner.Stopped() || !returnsForeignError(runner.Stack, ident.Name) {
		return
	}

	issue := rules.Issue{
		ArgStr1:  rules.PackContext2(ident.Name, rules.CurrentFunctionName(runner)),
		ID:       rules.ErrorNotWrappedID,
		Severity: r.Severity,
	}

	if !nonNilAtReturn(runner, ret, ident.Name) || !canReferenceFmt(runner) {
		runner.Report(ident.Pos(), issue)
		return
	}

	if !runner.CanFixUnsafe(rules.ErrorNotWrappedID, ident.Pos()) {
		runner.ReportUnsafeFixable(ident.Pos(), issue)
		return
	}

	name, ok := ensureImport(runner, "fmt", "fmt")
	if !ok {
		runner.Report(ident.Pos(), issue)
		return
	}

	// The printer places comments by position, so the call takes that of the identifier: a
	// comment before or after the identifier stays outside the call.
	pos := ident.Pos()
	ret.Results[0] = &ast.CallExpr{
		Fun:    selectorForImport(name, "Errorf", pos),
		Lparen: pos,
		Args:   []ast.Expr{&ast.BasicLit{ValuePos: pos, Kind: token.STRING, Value: `"%w"`}, ident},
		Rparen: ident.End(),
	}

	runner.Modified = true
	runner.ReportFixedUnsafe(ident.Pos(), issue)
}

// isSentinelName reports whether name follows the Go convention for sentinel errors, ErrFoo
// or errFoo. Callers compare sentinels with == or errors.Is; there is nothing to wrap.
func isSentinelName(name string) bool {
	rest, ok := strings.CutPrefix(name, "Err")
	if !ok {
		rest, ok = strings.CutPrefix(name, "err")
	}

	if !ok || rest == "" {
		return false
	}

	c := rest[0]

	return (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}

// nonNilAtReturn reports whether name cannot be nil at ret: ret sits directly in the body of
// `if name != nil` (or `nil != name`), and no statement before it in that body assigns or
// redeclares name, or takes its address.
func nonNilAtReturn(runner *rules.Runner, ret *ast.ReturnStmt, name string) bool {
	body, ok := runner.Ancestor(1).(*ast.BlockStmt)
	if !ok {
		return false
	}

	ifStmt, ok := runner.Ancestor(rules.Grandparent).(*ast.IfStmt)
	if !ok || ifStmt.Body != body || !isNotNilCheck(ifStmt.Cond, name) {
		return false
	}

	for _, stmt := range body.List {
		if stmt == ret {
			return true
		}

		if mayChange(stmt, name) {
			return false
		}
	}

	return false
}

func isNotNilCheck(cond ast.Expr, name string) bool {
	bin, ok := cond.(*ast.BinaryExpr)
	if !ok || bin.Op != token.NEQ {
		return false
	}

	return (isIdent(bin.X, name) && isIdent(bin.Y, "nil")) || (isIdent(bin.X, "nil") && isIdent(bin.Y, name))
}

func isIdent(expr ast.Expr, name string) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == name
}

// mayChange reports whether stmt may assign, redeclare or take the address of name, including
// inside closures it defines.
func mayChange(stmt ast.Stmt, name string) bool {
	changed := false

	ast.Inspect(stmt, func(n ast.Node) bool {
		if changed {
			return false
		}

		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				if isIdent(lhs, name) {
					changed = true
				}
			}
		case *ast.ValueSpec:
			for _, id := range n.Names {
				if id.Name == name {
					changed = true
				}
			}
		case *ast.RangeStmt:
			if isIdent(n.Key, name) || isIdent(n.Value, name) {
				changed = true
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND && isIdent(n.X, name) {
				changed = true
			}
		}

		return !changed
	})

	return changed
}

// canReferenceFmt reports whether the fix can call fmt.Errorf: no import other than "fmt"
// takes the name fmt, and no declaration in the file or the enclosing function shadows it. It
// changes nothing, and keeps its per-file and per-function answers.
func canReferenceFmt(runner *rules.Runner) bool {
	if runner.File == nil {
		return false
	}

	// The answer for the file stands for the whole walk: the only import a fix adds is "fmt".
	if !rules.Remember(&runner.Memo, "fmt-usable-in-file", func() bool {
		_, _, ok := lookupImport(runner.File, "fmt", "fmt")
		return ok && !declaresTopLevel(runner.File, "fmt")
	}) {
		return false
	}

	fn := runner.CurrentFunc
	if fn == nil {
		return true
	}

	return !rules.Remember(&fn.Memo, "fmt-declared-in-func", func() bool {
		return declaresInFunc(enclosingFuncNode(runner), "fmt")
	})
}

// declaresInFunc reports whether name is declared anywhere in fn: as a parameter, result,
// variable, constant or type. Any such declaration may shadow an import of the same name.
func declaresInFunc(fn ast.Node, name string) bool {
	if fn == nil {
		return false
	}

	found := false

	ast.Inspect(fn, func(n ast.Node) bool {
		if found {
			return false
		}

		switch n := n.(type) {
		case *ast.Field:
			for _, id := range n.Names {
				if id.Name == name {
					found = true
				}
			}
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE {
				for _, lhs := range n.Lhs {
					if isIdent(lhs, name) {
						found = true
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range n.Names {
				if id.Name == name {
					found = true
				}
			}
		case *ast.TypeSpec:
			if n.Name != nil && n.Name.Name == name {
				found = true
			}
		case *ast.RangeStmt:
			if n.Tok == token.DEFINE && (isIdent(n.Key, name) || isIdent(n.Value, name)) {
				found = true
			}
		}

		return !found
	})

	return found
}

func genDeclDeclares(d *ast.GenDecl, name string) bool {
	for _, spec := range d.Specs {
		switch s := spec.(type) {
		case *ast.ValueSpec:
			for _, id := range s.Names {
				if id.Name == name {
					return true
				}
			}
		case *ast.TypeSpec:
			if s.Name != nil && s.Name.Name == name {
				return true
			}
		}
	}

	return false
}

// enclosingFuncNode returns the outermost function declaration around the visited node, so
// declarations in enclosing closures are seen too.
func enclosingFuncNode(runner *rules.Runner) ast.Node {
	for _, n := range runner.Stack {
		switch n.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return n
		}
	}

	return nil
}

func selectorForImport(importName, ident string, pos token.Pos) ast.Expr {
	sel := &ast.Ident{NamePos: pos, Name: ident}
	if importName == "" {
		return sel
	}

	return &ast.SelectorExpr{X: &ast.Ident{NamePos: pos, Name: importName}, Sel: sel}
}
