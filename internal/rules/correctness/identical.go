package correctness

import (
	"bytes"
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// usualCases is the room for the cases of a switch: most have fewer.
const usualCases = 32

// part is a part of an if or a switch, with its text.
type part struct {
	node ast.Node
	text []byte
}

// indexOf returns the index of the part of list with a text, or -1.
func indexOf(list []part, text []byte) int {
	return slices.IndexFunc(list, func(p part) bool { return bytes.Equal(p.text, text) })
}

// NoIdenticalConditions reports a condition that comes twice in a chain of else if, or in a switch without
// a value: what is under the second one never runs.
func NoIdenticalConditions(runner *rules.Runner, node ast.Node) {
	switch n := node.(type) {
	case *ast.IfStmt:
		if above := sameAbove(runner, n); above != nil {
			runner.Report(n.Cond.Pos(), rules.Issue{ArgInt1: runner.Line(above.Cond.Pos())})
		}
	case *ast.SwitchStmt:
		if n.Tag != nil {
			return // the compiler finds those that are constants
		}

		seen := make([]part, 0, usualCases)

		for _, clause := range n.Body.List {
			for _, expr := range clause.(*ast.CaseClause).List {
				text := runner.Text(expr.Pos(), expr.End())
				isImpure := func(p part) bool { return !scope.IsPure(runner, p.node) }

				if i := indexOf(seen, text); i >= 0 && !slices.ContainsFunc(seen[i:], isImpure) {
					runner.Report(expr.Pos(), rules.Issue{ArgInt1: runner.Line(seen[i].node.Pos())})
				}

				seen = append(seen, part{expr, text})
			}
		}
	}
}

// sameAbove returns the one with the same condition as n among the ifs that it is an else of, or nil. One
// that declares names ends the search, since they can hide those of the ones above it.
func sameAbove(runner *rules.Runner, n *ast.IfStmt) *ast.IfStmt {
	for i, below := 1, n; below.Init == nil; i++ {
		above, ok := runner.Ancestor(i).(*ast.IfStmt)
		if !ok || above.Else != ast.Stmt(below) {
			return nil
		}

		if runner.IsSameCode(above.Cond, n.Cond) {
			for between := above; between != n; between = between.Else.(*ast.IfStmt) {
				if !scope.IsPure(runner, between.Cond) {
					return nil
				}
			}

			return above
		}

		below = above
	}

	return nil
}

// The messages of NoIdenticalBranches.
const (
	bothSame = iota
	sameAsAbove
)

// NoIdenticalBranches returns the check for two branches of an if or a switch that do the same. With
// allowDefault, the default of a switch can repeat one of its cases.
func NoIdenticalBranches(allowDefault bool) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		switch n := node.(type) {
		case *ast.IfStmt:
			identicalElse(runner, n)
		case *ast.SwitchStmt:
			// Without a value, the order of the cases matters, and each one may ask what the ones above it did not.
			if n.Tag != nil {
				identicalClauses(runner, n, allowDefault)
			}
		}
	}
}

// identicalElse reports an if whose else does what its block does, or the else if that does.
func identicalElse(runner *rules.Runner, n *ast.IfStmt) {
	at, kind := n.Pos(), bothSame
	next, _ := n.Else.(*ast.BlockStmt)

	if chained, ok := n.Else.(*ast.IfStmt); ok && chained.Init == nil {
		at, next, kind = chained.Pos(), chained.Body, sameAsAbove
	}

	if next != nil && len(next.List) > 0 && bytes.Equal(blockText(runner, n.Body), blockText(runner, next)) {
		runner.Report(at, rules.Issue{ArgInt1: uint32(kind), ArgInt2: runner.Line(n.Pos())})
	}
}

func blockText(runner *rules.Runner, block *ast.BlockStmt) []byte {
	return bytes.TrimSpace(rules.WithoutSuppressions(runner.Text(block.Lbrace+1, block.Rbrace)))
}

// identicalClauses reports a case that does what one before it does.
func identicalClauses(runner *rules.Runner, n *ast.SwitchStmt, allowDefault bool) {
	seen := make([]part, 0, usualCases)

	for _, stmt := range n.Body.List {
		clause := stmt.(*ast.CaseClause)
		if len(clause.Body) == 0 || fallsThrough(clause) || allowDefault && clause.List == nil {
			continue
		}

		// The comments count, also the one at the end of the last line.
		end := clause.End()
		text := runner.Text(clause.Colon+1, end+token.Pos(len(runner.RestOfLine(end))))
		text = bytes.TrimSpace(rules.WithoutSuppressions(text))

		if i := indexOf(seen, text); i >= 0 {
			runner.Report(clause.Pos(), rules.Issue{ArgInt1: sameAsAbove, ArgInt2: runner.Line(seen[i].node.Pos())})
		}

		seen = append(seen, part{clause, text})
	}
}

func fallsThrough(clause *ast.CaseClause) bool {
	last, ok := clause.Body[len(clause.Body)-1].(*ast.BranchStmt)
	return ok && last.Tok == token.FALLTHROUGH
}
