package style

import (
	"bytes"
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/flow"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// NoSuperfluousElse returns the check for an else after blocks that never get to their end. With
// keepScope, it leaves alone those whose names would be seen by the code after them. With skipBools, those
// of no-redundant-bool-if are left to it: they need no if either.
func NoSuperfluousElse(keepScope, skipBools bool) rules.Check {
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
		if !c.find(stmt) || keepScope && c.widensScope() {
			return
		}

		if _, isChoice := flow.BoolChoice(runner, stmt); isChoice && skipBools {
			return
		}

		issue := rules.Issue{ArgInt1: uint32(end - flow.Return)}
		if end == flow.Panic || end == flow.Exit {
			issue.ArgStr1 = flow.Called(stmt.Body)
		}

		runner.ReportFixable(elseOf(runner, stmt), issue, c.outdent(stmt))
	}
}

// elseOf returns the position of the else of an if. The comments around it can have the word too.
func elseOf(runner *rules.Runner, stmt *ast.IfStmt) token.Pos {
	for pos := stmt.Body.End(); ; {
		text := runner.Text(pos, stmt.Else.Pos())
		at := bytes.Index(text, []byte("else"))

		comment := bytes.Index(text[:at], []byte("/*"))
		if comment < 0 {
			return pos + token.Pos(at)
		}

		pos += token.Pos(comment + bytes.Index(text[comment:], []byte("*/")) + len("*/"))
	}
}

// chain is an if with all the ones that it is the else of.
type chain struct {
	runner *rules.Runner
	body   *ast.BlockStmt // the block to outdent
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

// widensScope reports whether the code after the chain would see more names with the block outdented.
func (c *chain) widensScope() bool {
	return !c.isLast() && (len(c.initialized) > 0 || len(declared(c.body.List)) > 0)
}

// keepsNames reports whether every name means the same with the block outdented.
func (c *chain) keepsNames() bool {
	names := declared(c.body.List)

	return flow.List(c.runner.Stack[c.list]) != nil && !c.usesInitialized() &&
		(len(names) == 0 || c.isLast() && !c.isInElse() && !slices.ContainsFunc(names, c.isDeclared))
}

// isInElse reports whether the block that has the chain is an else that can lose its braces too. New names
// wait until it has, or they would get into the block around that one, which may use them already.
func (c *chain) isInElse() bool {
	above, ok := c.runner.Stack[c.list-1].(*ast.IfStmt)
	return ok && above.Else == c.runner.Stack[c.list] && flow.OfList(c.runner, above.Body.List) != flow.None
}

// outdent returns the edits that take the braces and the else away, or nil when a name would then mean
// something else.
func (c *chain) outdent(stmt *ast.IfStmt) *rules.Edit {
	if !c.keepsNames() {
		return nil
	}

	from, to := c.body.Lbrace+1, c.body.Rbrace+1

	code := bytes.TrimRight(c.runner.Text(from, c.body.Rbrace), " \t\r\n")
	if len(code) == 0 {
		return c.runner.Replace(stmt.Body.End(), to, "")
	}

	// What follows the brace would go into a comment at the end of the code.
	last := code[bytes.LastIndexByte(code, '\n')+1:]
	if rules.HasComment(last) && len(bytes.TrimSpace(c.runner.RestOfLine(to))) > 0 {
		return nil
	}

	return c.runner.Replace(stmt.Body.End(), from, c.runner.LineBreak()).
		Then(c.runner.Replace(from+token.Pos(len(code)), to, ""))
}

// usesInitialized reports whether the block has one of the names that an if of the chain declares.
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
