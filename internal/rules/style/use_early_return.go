package style

import (
	"bytes"
	"go/ast"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
)

// nothingAfter is the message of UseEarlyReturn for an if at the end of a function or a loop. The ones
// before it say how an else ends.
const nothingAfter = uint32(flow.Exit-flow.Return) + 1

// braceLines is how many lines of a block are not of the code in it.
const braceLines = 2

// UseEarlyReturn returns the check for an if whose else leaves, while its own block goes on: the other way
// around, that block needs no else. With keepScope, it leaves alone those whose names would be seen by the
// code after them. With limit, it also reports an if with more lines that has nothing after it.
func UseEarlyReturn(keepScope bool, limit int) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		stmt := node.(*ast.IfStmt)
		if len(stmt.Body.List) == 0 {
			return // no-empty-blocks has something to say of it
		}

		var issue rules.Issue

		switch other := stmt.Else.(type) {
		case *ast.BlockStmt:
			end := flow.OfList(runner, other.List)
			if end == flow.None || end >= flow.All || flow.OfList(runner, stmt.Body.List) != flow.None ||
				isMainPath(runner, other, stmt.Body) {
				return
			}

			if issue.ArgInt1 = uint32(end - flow.Return); end == flow.Panic || end == flow.Exit {
				issue.ArgStr1 = flow.Called(other)
			}
		case nil:
			lines := runner.Lines(stmt.Body) - braceLines
			if limit == 0 || lines <= limit || wayOut(runner, stmt) == "" {
				return
			}

			issue.ArgInt1, issue.ArgInt2 = nothingAfter, uint32(lines)
		default:
			return
		}

		c := chain{runner: runner, body: stmt.Body}
		if !c.find(stmt) || keepScope && c.widensScope() {
			return
		}

		opposite, exact := flow.Opposite(runner, stmt.Cond)

		switch {
		case opposite == "":
		case exact:
			runner.ReportFixable(stmt.Pos(), issue, c.leaveFirst(stmt, opposite))
		default:
			runner.ReportUnsafeFixable(stmt.Pos(), issue, c.leaveFirst(stmt, opposite))
		}
	}
}

// isMainPath reports whether an else is no way out but a path of its own: it has more lines than the block
// of the if, and blocks inside, such as those of a loop.
func isMainPath(runner *rules.Runner, other, body *ast.BlockStmt) bool {
	return runner.Lines(other) > runner.Lines(body) &&
		has(other, func(inner *ast.BlockStmt) bool { return inner != other })
}

// wayOut returns the statement that leaves the function or the loop that ends with stmt, or "".
func wayOut(runner *rules.Runner, stmt *ast.IfStmt) string {
	if list := flow.List(runner.Parent); len(list) == 0 || list[len(list)-1] != ast.Stmt(stmt) {
		return ""
	}

	switch runner.Ancestor(rules.Grandparent).(type) {
	case *ast.FuncDecl, *ast.FuncLit:
		return "return"
	case *ast.ForStmt, *ast.RangeStmt:
		return "continue"
	}

	return ""
}

// leaveFirst returns the edits that give an if the opposite condition and the block that leaves, and put its
// own block after it. They are nil when a name would then mean something else, or a comment might not be
// true any more. A composite literal in the condition may need the parentheses around it.
func (c *chain) leaveFirst(stmt *ast.IfStmt, opposite string) *rules.Edit {
	r, end := c.runner, c.runner.LineBreak()

	leave, between := "{"+end+wayOut(r, stmt)+end+"}", []byte(nil)
	if stmt.Else != nil {
		leave, between = r.Code(stmt.Else), r.Text(stmt.Body.End(), stmt.Else.Pos())
	}

	if !c.keepsNames() || has[*ast.CompositeLit](stmt.Cond, nil) || isComment(r.LineAbove(stmt.Pos())) ||
		rules.HasComment(between) || len(bytes.TrimSpace(r.RestOfLine(stmt.End()))) > 0 {
		return nil
	}

	block := bytes.TrimSpace(r.Text(stmt.Body.Lbrace+1, stmt.Body.Rbrace))

	return r.Replace(stmt.Cond.Pos(), stmt.Cond.End(), opposite).Then(&rules.Edit{
		Text:  leave + end + end + string(block),
		Start: r.Offset(stmt.Body.Pos()), End: r.Offset(stmt.End()),
	})
}

// isComment reports whether a line is a comment, or the end of one.
func isComment(line []byte) bool {
	line = bytes.TrimSpace(line)
	return bytes.HasPrefix(line, []byte("//")) || bytes.HasSuffix(line, []byte("*/"))
}
