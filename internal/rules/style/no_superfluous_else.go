package style

import (
	"bytes"
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoSuperfluousElse returns the check for an else after blocks that never get to their end. With
// keepScope, it leaves alone those whose names would be seen by the code after them.
func NoSuperfluousElse(keepScope bool) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		stmt := node.(*ast.IfStmt)

		body, ok := stmt.Else.(*ast.BlockStmt)
		if !ok {
			return
		}

		end := flow.OfList(runner, stmt.Body.List)
		if end == flow.None || end >= flow.All {
			return
		}

		c := chain{runner: runner, body: body}
		if !c.find(stmt) || keepScope && !c.isLast() && (len(c.initialized) > 0 || len(declared(body.List)) > 0) {
			return
		}

		issue := rules.Issue{ArgInt1: uint32(end - flow.Return)}
		if end == flow.Panic || end == flow.Exit {
			issue.ArgStr1 = flow.Called(stmt.Body)
		}

		pos := stmt.Body.End()
		pos += token.Pos(bytes.LastIndex(runner.Text(pos, body.Pos()), []byte("else")))

		runner.ReportFixable(pos, issue, c.outdent(stmt))
	}
}

// chain is an if with all the ones that it is the else of, and an else at the end.
type chain struct {
	runner *rules.Runner
	body   *ast.BlockStmt // of the else
	// top is the first if, and list is the place in the stack of the block that has it.
	top  *ast.IfStmt
	list int
	// initialized are the names that the ifs declare before their conditions.
	initialized []*ast.Ident
}

// find looks for the ifs before stmt, the node being visited, and reports whether none of them lets the
// flow through.
func (c *chain) find(stmt *ast.IfStmt) bool {
	c.top, c.list = stmt, len(c.runner.Stack)-rules.Grandparent
	c.initialized = declared([]ast.Stmt{stmt.Init})

	for ; ; c.list-- {
		above, ok := c.runner.Stack[c.list].(*ast.IfStmt)
		if !ok || above.Else != ast.Stmt(c.top) {
			return true
		}

		if flow.OfList(c.runner, above.Body.List) == flow.None {
			return false
		}

		c.top, c.initialized = above, append(c.initialized, declared([]ast.Stmt{above.Init})...)
	}
}

// isLast reports whether nothing comes after the chain in its block.
func (c *chain) isLast() bool {
	list := flow.List(c.runner.Stack[c.list])
	return len(list) > 0 && list[len(list)-1] == ast.Stmt(c.top)
}

// outdent returns the edits that take the braces and the else away, or nil when a name would then mean
// something else.
func (c *chain) outdent(stmt *ast.IfStmt) *rules.Edit {
	names := declared(c.body.List)

	if flow.List(c.runner.Stack[c.list]) == nil || len(names) > 0 && !c.isLast() || c.usesInitialized() {
		return nil
	}

	for _, name := range names {
		if c.isDeclared(name) {
			return nil
		}
	}

	from, to := c.body.Lbrace+1, c.body.Rbrace+1

	code := bytes.TrimRight(c.runner.Text(from, c.body.Rbrace), " \t\r\n")
	if len(code) == 0 {
		return c.runner.Replace(stmt.Body.End(), to, "")
	}

	return c.runner.Replace(stmt.Body.End(), from, c.runner.LineBreak()).
		Then(c.runner.Replace(from+token.Pos(len(code)), to, ""))
}

// usesInitialized reports whether the else has one of the names that an if before it declares.
func (c *chain) usesInitialized() (uses bool) {
	if len(c.initialized) == 0 {
		return false
	}

	ast.Inspect(c.body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			for _, name := range c.initialized {
				uses = uses || name.Name == id.Name
			}
		}

		return !uses
	})

	return uses
}

// isDeclared reports whether the block that has the chain declares a name before it. The parameters of a
// function are in the block of its body.
func (c *chain) isDeclared(name *ast.Ident) bool {
	stack := c.runner.Stack[:c.list+1]

	d, at := scope.Find(stack, name)
	if d == nil || at == c.list {
		return d != nil
	}

	switch n := stack[at].(type) {
	case *ast.FuncDecl, *ast.FuncLit:
		return at == c.list-1
	case *ast.TypeSwitchStmt:
		// Each case has the v of switch v := x.(type).
		assign, ok := n.Assign.(*ast.AssignStmt)
		return at == c.list-rules.Grandparent && ok && scope.IsNamed(assign.Lhs[0], name.Name)
	}

	return false
}

// declared returns the names that statements add to their block.
func declared(list []ast.Stmt) (names []*ast.Ident) {
	for _, stmt := range list {
		switch s := stmt.(type) {
		case *ast.AssignStmt:
			if s.Tok != token.DEFINE {
				continue
			}

			for _, expr := range s.Lhs {
				if id, ok := expr.(*ast.Ident); ok && id.Name != "_" {
					names = append(names, id)
				}
			}
		case *ast.DeclStmt:
			for _, spec := range s.Decl.(*ast.GenDecl).Specs {
				switch sp := spec.(type) {
				case *ast.ValueSpec:
					names = append(names, sp.Names...)
				case *ast.TypeSpec:
					names = append(names, sp.Name)
				}
			}
		}
	}

	return names
}
