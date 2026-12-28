package linter

import (
	"go/ast"
	"go/token"

	"github.com/serenitysz/serenity/internal/rules"
)

// nestingHint is how deep the syntax tree of nearly every file nests.
const nestingHint = 64

// walker runs the active rules on the nodes of one file, parents before children, in the
// order of ast.Walk.
//
// ast.Inspect would decide what a node is four times: to find its children, its rules, the
// state it changes and whether it is a leaf. Here one type switch does, and a node whose type
// its parent already knows needs none. Identifiers and selectors of identifiers, over half of
// a file's nodes, are skipped where they are found: no rule looks at them alone.
//
// Rules may replace a node in its parent while they run, so children are read after them.
type walker struct {
	runner *rules.Runner
	active *ActiveRules
	stack  []ast.Node // from the file down to the node being visited
}

// runFile runs the active rules on every node of file, keeping runner's view of the
// ancestors and of the enclosing function in step with the walk.
func (l *Linter) runFile(runner *rules.Runner, file *ast.File, active *ActiveRules) {
	if active == nil {
		return
	}

	w := walker{runner: runner, active: active, stack: runner.Stack}

	w.enter(file, active.File)

	for _, decl := range file.Decls {
		w.decl(decl)
	}
}

// enter visits node and makes it the parent of the nodes visited until leave.
func (w *walker) enter(node ast.Node, active []rules.Rule) {
	w.stack = append(w.stack, node)

	if len(active) > 0 {
		w.run(node, active)
	}
}

func (w *walker) leave() {
	w.stack = w.stack[:len(w.stack)-1]
}

func (w *walker) run(node ast.Node, active []rules.Rule) {
	r := w.runner
	r.Stack = w.stack
	r.Parent = nil

	if parent := len(w.stack) - rules.Grandparent; parent >= 0 {
		r.Parent = w.stack[parent]
	}

	for _, rule := range active {
		rule.Run(r, node)
	}
}

func (w *walker) decl(decl ast.Decl) {
	switch n := decl.(type) {
	case *ast.FuncDecl:
		w.funcDecl(n)
	case *ast.GenDecl:
		w.genDecl(n)
	}
}

func (w *walker) funcDecl(n *ast.FuncDecl) {
	r := w.runner
	fn, depth := r.CurrentFunc, r.LoopDepth
	r.CurrentFunc, r.LoopDepth = functionContext(n.Name.Name, n.Type), 0

	w.enter(n, w.active.FuncDecl)
	w.fields(n.Recv)
	w.funcType(n.Type)
	w.block(n.Body)
	w.leave()

	r.CurrentFunc, r.LoopDepth = fn, depth
}

func (w *walker) funcLit(n *ast.FuncLit) {
	r := w.runner
	fn, depth := r.CurrentFunc, r.LoopDepth
	r.CurrentFunc, r.LoopDepth = functionContext("anonymous", n.Type), 0

	w.enter(n, w.active.FuncLit)
	w.funcType(n.Type)
	w.block(n.Body)
	w.leave()

	r.CurrentFunc, r.LoopDepth = fn, depth
}

func (w *walker) genDecl(n *ast.GenDecl) {
	constants := n.Tok == token.CONST
	if constants {
		w.runner.ConstDepth++
	}

	w.enter(n, nil)

	for _, spec := range n.Specs {
		switch s := spec.(type) {
		case *ast.ValueSpec:
			w.enter(s, w.active.ValueSpec)
			w.expr(s.Type)
			w.exprs(s.Values)
			w.leave()
		case *ast.TypeSpec:
			w.enter(s, w.active.TypeSpec)
			w.fields(s.TypeParams)
			w.expr(s.Type)
			w.leave()
		case *ast.ImportSpec:
			w.enter(s, w.active.ImportSpec)
			w.literal(s.Path)
			w.leave()
		}
	}

	w.leave()

	if constants {
		w.runner.ConstDepth--
	}
}

func (w *walker) funcType(n *ast.FuncType) {
	w.enter(n, nil)
	w.fields(n.TypeParams)
	w.fields(n.Params)
	w.fields(n.Results)
	w.leave()
}

// fields walks a list of parameters, results, struct fields or interface methods. It may be nil.
func (w *walker) fields(n *ast.FieldList) {
	if n == nil {
		return
	}

	w.enter(n, nil)

	for _, field := range n.List {
		w.enter(field, w.active.Field)
		w.expr(field.Type)

		if field.Tag != nil {
			w.literal(field.Tag)
		}

		w.leave()
	}

	w.leave()
}

func (w *walker) literal(n *ast.BasicLit) {
	if len(w.active.BasicLit) > 0 {
		w.enter(n, w.active.BasicLit)
		w.leave()
	}
}

func (w *walker) call(n *ast.CallExpr) {
	w.enter(n, w.active.CallExpr)
	w.expr(n.Fun)
	w.exprs(n.Args)
	w.leave()
}

func (w *walker) exprs(list []ast.Expr) {
	for _, e := range list {
		w.expr(e)
	}
}

// expr walks an expression or a type, which may be nil.
// @serenity-ignore max-func-lines: one case per kind of node
func (w *walker) expr(expr ast.Expr) {
	switch n := expr.(type) {
	case nil, *ast.Ident:
		return

	case *ast.BasicLit:
		w.literal(n)
		return

	case *ast.SelectorExpr:
		if _, ok := n.X.(*ast.Ident); ok {
			return
		}

		w.enter(n, nil)
		w.expr(n.X)

	case *ast.CallExpr:
		w.call(n)
		return

	case *ast.FuncLit:
		w.funcLit(n)
		return

	case *ast.FuncType:
		w.funcType(n)
		return

	case *ast.BinaryExpr:
		w.enter(n, w.active.BinaryExpr)
		w.expr(n.X)
		w.expr(n.Y)

	case *ast.UnaryExpr:
		w.enter(n, nil)
		w.expr(n.X)

	case *ast.StarExpr:
		w.enter(n, nil)
		w.expr(n.X)

	case *ast.ParenExpr:
		w.enter(n, nil)
		w.expr(n.X)

	case *ast.CompositeLit:
		w.enter(n, nil)
		w.expr(n.Type)
		w.exprs(n.Elts)

	case *ast.KeyValueExpr:
		w.enter(n, nil)
		w.expr(n.Key)
		w.expr(n.Value)

	case *ast.IndexExpr:
		w.enter(n, nil)
		w.expr(n.X)
		w.expr(n.Index)

	case *ast.IndexListExpr:
		w.enter(n, nil)
		w.expr(n.X)
		w.exprs(n.Indices)

	case *ast.SliceExpr:
		w.enter(n, nil)
		w.expr(n.X)
		w.expr(n.Low)
		w.expr(n.High)
		w.expr(n.Max)

	case *ast.TypeAssertExpr:
		w.enter(n, nil)
		w.expr(n.X)
		w.expr(n.Type)

	case *ast.ArrayType:
		w.enter(n, nil)
		w.expr(n.Len)
		w.expr(n.Elt)

	case *ast.MapType:
		w.enter(n, nil)
		w.expr(n.Key)
		w.expr(n.Value)

	case *ast.StructType:
		w.enter(n, nil)
		w.fields(n.Fields)

	case *ast.InterfaceType:
		w.enter(n, nil)
		w.fields(n.Methods)

	case *ast.ChanType:
		w.enter(n, nil)
		w.expr(n.Value)

	case *ast.Ellipsis:
		w.enter(n, nil)
		w.expr(n.Elt)

	default: // *ast.BadExpr: files with syntax errors are not walked
		return
	}

	w.leave()
}

func (w *walker) stmts(list []ast.Stmt) {
	for _, s := range list {
		w.stmt(s)
	}
}

// block walks a block, which may be nil: a function without a body.
func (w *walker) block(n *ast.BlockStmt) {
	if n == nil {
		return
	}

	w.enter(n, w.active.BlockStmt)
	w.stmts(n.List)
	w.leave()
}

// stmt walks a statement, which may be nil.
// @serenity-ignore max-func-lines: one case per kind of node
func (w *walker) stmt(stmt ast.Stmt) {
	switch n := stmt.(type) {
	case *ast.ExprStmt:
		w.enter(n, nil)
		w.expr(n.X)

	case *ast.AssignStmt:
		w.enter(n, w.active.AssignStmt)
		w.exprs(n.Lhs)
		w.exprs(n.Rhs)

	case *ast.IfStmt:
		w.enter(n, nil)
		w.stmt(n.Init)
		w.expr(n.Cond)
		w.block(n.Body)
		w.stmt(n.Else)

	case *ast.ReturnStmt:
		w.enter(n, w.active.ReturnStmt)
		w.exprs(n.Results)

	case *ast.BlockStmt:
		w.block(n)
		return

	case *ast.ForStmt:
		w.runner.LoopDepth++
		w.enter(n, w.active.ForStmt)
		w.stmt(n.Init)
		w.expr(n.Cond)
		w.stmt(n.Post)
		w.block(n.Body)
		w.runner.LoopDepth--

	case *ast.RangeStmt:
		w.runner.LoopDepth++
		w.enter(n, w.active.RangeStmt)
		w.expr(n.Key)
		w.expr(n.Value)
		w.expr(n.X)
		w.block(n.Body)
		w.runner.LoopDepth--

	case *ast.CaseClause:
		w.enter(n, nil)
		w.exprs(n.List)
		w.stmts(n.Body)

	case *ast.SwitchStmt:
		w.enter(n, nil)
		w.stmt(n.Init)
		w.expr(n.Tag)
		w.block(n.Body)

	case *ast.TypeSwitchStmt:
		w.enter(n, nil)
		w.stmt(n.Init)
		w.stmt(n.Assign)
		w.block(n.Body)

	case *ast.SelectStmt:
		w.enter(n, nil)
		w.block(n.Body)

	case *ast.CommClause:
		w.enter(n, nil)
		w.stmt(n.Comm)
		w.stmts(n.Body)

	case *ast.DeclStmt:
		w.enter(n, nil)
		w.decl(n.Decl)

	case *ast.DeferStmt:
		w.enter(n, w.active.DeferStmt)
		w.call(n.Call)

	case *ast.GoStmt:
		w.enter(n, nil)
		w.call(n.Call)

	case *ast.IncDecStmt:
		w.enter(n, nil)
		w.expr(n.X)

	case *ast.SendStmt:
		w.enter(n, nil)
		w.expr(n.Chan)
		w.expr(n.Value)

	case *ast.LabeledStmt:
		w.enter(n, nil)
		w.stmt(n.Stmt)

	default: // nil, and statements without children: *ast.BranchStmt, *ast.EmptyStmt
		return
	}

	w.leave()
}
