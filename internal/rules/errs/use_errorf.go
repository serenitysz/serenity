package errs

import (
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// UseErrorf reports errors.New(fmt.Sprintf(...)), and the methods of a test that get a Sprintf too.
func UseErrorf(runner *rules.Runner, node ast.Node) {
	call := node.(*ast.CallExpr)

	printed, isNew := formatsFirst(runner, call)
	if printed == nil {
		return
	}

	name := rules.ExprName(call.Fun)
	instead := name + "f"

	var fix *rules.Edit

	if isNew {
		instead = errorfOf(printed)
		fix = useErrorf(runner, call, printed, instead)
	} else {
		fix = useInstead(runner, call, printed, instead)
	}

	runner.ReportFixable(call.Pos(), rules.Issue{ArgStr1: rules.PackContext2(instead, name)}, fix)
}

// formatsFirst returns the fmt.Sprintf that is the only argument of a call which has a form that formats,
// or nil, and whether that is errors.New.
func formatsFirst(runner *rules.Runner, call *ast.CallExpr) (printed *ast.CallExpr, isNew bool) {
	if len(call.Args) != 1 {
		return nil, false
	}

	fn, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}

	printed, ok = call.Args[0].(*ast.CallExpr)
	if !ok || !scope.Is(runner, printed.Fun, "fmt", "Sprintf") {
		return nil, false
	}

	switch fn.Sel.Name {
	case "New":
		if scope.Is(runner, fn, "errors", "New") {
			return printed, true
		}
	case "Error", "Fatal", "Log", "Skip":
		if scope.IsTesting(runner, fn.X) {
			return printed, false
		}
	}

	return nil, false
}

// useInstead returns the edits that give the arguments of printed to another function than that of call.
func useInstead(runner *rules.Runner, call, printed *ast.CallExpr, name string) *rules.Edit {
	return runner.Replace(call.Pos(), printed.Lparen, name).Then(runner.Replace(printed.End(), call.End(), ""))
}

// useErrorf is useInstead for errors.New. When nothing else in the file needs the errors package, all of
// these calls share one fix, which takes the import away too.
func useErrorf(runner *rules.Runner, call, printed *ast.CallExpr, name string) *rules.Edit {
	all := rules.Remember(&runner.Memo, "errors", func() *errorsUses { return findErrorsUses(runner) })
	if all.others {
		return useInstead(runner, call, printed, name)
	}

	return all.fix
}

// errorsUses is how a file uses the errors package.
type errorsUses struct {
	others bool        // some use stays after the fixes
	fix    *rules.Edit // when none does
}

func findErrorsUses(runner *rules.Runner) *errorsUses {
	var uses errorsUses

	at := *runner // with a stack of its own, which goes over the file
	at.Stack = nil

	ast.Inspect(runner.File, func(n ast.Node) bool {
		switch {
		case uses.others:
			return false
		case n == nil:
			at.Stack = at.Stack[:len(at.Stack)-1]
			return true
		}

		at.Stack = append(at.Stack, n)

		if fn, ok := n.(*ast.SelectorExpr); ok && scope.Is(&at, fn, "errors", fn.Sel.Name) {
			uses.add(&at, fn)
		}

		return true
	})

	uses.fix = uses.fix.Then(removeImport(runner, "errors"))

	return &uses
}

// add adds a use of the package, fn, which is the last node of the stack of at.
func (u *errorsUses) add(at *rules.Runner, fn *ast.SelectorExpr) {
	call, ok := at.Ancestor(1).(*ast.CallExpr)
	if !ok || call.Fun != ast.Expr(fn) || at.Suppressed(call.Pos()) {
		u.others = true
		return
	}

	printed, isNew := formatsFirst(at, call)
	if !isNew {
		u.others = true
		return
	}

	edits := useInstead(at, call, printed, errorfOf(printed))
	u.others = edits == nil

	if u.fix != nil {
		edits = edits.Then(u.fix)
	}

	u.fix = edits
}

// errorfOf returns the name of the Errorf that is next to the Sprintf of a call.
func errorfOf(printed *ast.CallExpr) string {
	return rules.ExprName(printed.Fun.(*ast.SelectorExpr).X) + ".Errorf"
}
