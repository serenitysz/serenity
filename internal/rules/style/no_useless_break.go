package style

import (
	"bytes"
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
)

// The messages of NoUselessBreak.
const (
	endsAnyway = iota
	missesLoop
)

// NoUselessBreak reports a break at the end of a case, which ends there without it too. A case with nothing
// else can keep it: it says that there is nothing to do. When a loop ends with a select, it cannot, since
// there it is meant for the loop.
func NoUselessBreak(runner *rules.Runner, node ast.Node) {
	list, keyword := flow.List(node), "switch"
	if _, ok := node.(*ast.CommClause); ok {
		keyword = "select"
	}

	if len(list) == 0 || len(list) == 1 && (keyword == "switch" || !endsLoop(runner)) {
		return
	}

	last, ok := list[len(list)-1].(*ast.BranchStmt)
	if !ok || last.Tok != token.BREAK || last.Label != nil || !isReached(runner, list) {
		return
	}

	if runner.LoopDepth > 0 {
		issue := rules.Issue{ArgStr1: keyword, ArgInt1: missesLoop}
		runner.ReportUnsafeFixable(last.Pos(), issue, dropLast(runner, last))
	} else {
		runner.ReportFixable(last.Pos(), rules.Issue{ArgInt1: endsAnyway}, dropLast(runner, last))
	}
}

// endsLoop reports whether the select of the visited case is the last statement of a loop.
func endsLoop(runner *rules.Runner) bool {
	const block = rules.Grandparent + 1 // the one that the select is in

	switch runner.Ancestor(block + 1).(type) {
	case *ast.ForStmt, *ast.RangeStmt:
		list := flow.List(runner.Ancestor(block))
		return len(list) > 0 && list[len(list)-1] == runner.Ancestor(rules.Grandparent)
	}

	return false
}

// isReached reports whether the last statement of a list can run. If not, no-unreachable-code has something
// to say of what comes after an end, unless that is a return right after a call such as os.Exit.
func isReached(runner *rules.Runner, list []ast.Stmt) bool {
	last := len(list) - 1
	_, isReturn := list[last].(*ast.ReturnStmt)

	for i := last; i > 0; i-- {
		if _, isLabeled := list[i].(*ast.LabeledStmt); isLabeled {
			return true // a goto can get there
		}

		end := flow.Of(runner, list[i-1])
		if end != flow.None && (end.Known() || !isReturn || i < last) {
			return false
		}
	}

	return true
}

// dropLast returns the edit that takes away stmt, the last statement of a block, or nil when a comment comes
// after it in its line.
func dropLast(runner *rules.Runner, stmt ast.Stmt) *rules.Edit {
	rest, space := runner.RestOfLine(stmt.End()), " \t\r\n"
	if rules.HasComment(rest) {
		return nil
	}

	if len(bytes.TrimSpace(rest)) > 0 {
		space = " \t" // what comes after it would be a part of a comment above
	}

	before := bytes.TrimRight(runner.Text(runner.File.FileStart, stmt.Pos()), space)

	return runner.Replace(runner.File.FileStart+token.Pos(len(before)), stmt.End(), "")
}
