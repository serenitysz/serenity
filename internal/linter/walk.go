package linter

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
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
	// params are those of the functions around the node being visited, when a rule asks which are not
	// used, and unused is how many nothing has used yet. keys may use some of them.
	params []param
	unused int
	keys   []key
}

// param is a parameter or a receiver of the function fn.
type param struct {
	id   *ast.Ident
	fn   ast.Node
	used bool
	// hidden is set when something in the function has the same name: only then takes it a search to know
	// what the name means.
	hidden bool
}

// key is one of a composite literal of a type, with the name of a parameter. In a struct it is a field.
type key struct {
	param int
	of    ast.Expr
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

	w.run(file, active.FileEnd)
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

	r.Run(active, node)
}

// name visits an identifier that its parent, the last node of the stack, declares.
func (w *walker) name(id *ast.Ident) {
	if id == nil || id.Name == "_" || id.Name == "." {
		return
	}

	if w.unused > 0 {
		for i := range w.params {
			w.params[i].hidden = w.params[i].hidden || w.params[i].id.Name == id.Name
		}
	}

	if len(w.active.Name) > 0 {
		w.enter(id, w.active.Name)
		w.leave()
	}
}

func (w *walker) names(list []*ast.Ident) {
	for _, id := range list {
		w.name(id)
	}
}

// defined visits a name on the left side of a := or a range. Anything else there does not compile.
//
// A := does not declare the names that its block has already, so what the rules say of one of these is dropped.
// They run first since few names have an issue, and to know if a name is declared takes a search.
func (w *walker) defined(expr ast.Expr) {
	id, ok := expr.(*ast.Ident)
	if !ok {
		w.expr(expr)
		return
	}

	issues := w.runner.Issues
	before := len(*issues)

	w.name(id)

	if len(*issues) > before && scope.Reassigns(w.stack, id) {
		*issues = (*issues)[:before]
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
	w.name(n.Name)
	w.funcType(n.Type)
	w.body(n.Body, n.Recv, n.Type.Params)
	w.run(n, w.active.FuncEnd)
	w.leave()

	r.CurrentFunc, r.LoopDepth = fn, depth
}

func (w *walker) funcLit(n *ast.FuncLit) {
	r := w.runner
	fn, depth := r.CurrentFunc, r.LoopDepth
	r.CurrentFunc, r.LoopDepth = functionContext("anonymous", n.Type), 0

	w.enter(n, w.active.FuncLit)
	w.funcType(n.Type)
	w.body(n.Body, n.Type.Params)
	w.leave()

	r.CurrentFunc, r.LoopDepth = fn, depth
}

// body walks the body of the function being visited, which may be nil, and then runs the rules about the
// names of lists that it does not use.
func (w *walker) body(n *ast.BlockStmt, lists ...*ast.FieldList) {
	if len(w.active.Unused) == 0 || n == nil {
		w.block(n)
		return
	}

	first, fn := len(w.params), w.stack[len(w.stack)-1]

	for _, list := range lists {
		if list == nil {
			continue
		}

		for _, field := range list.List {
			for _, id := range field.Names {
				if id.Name != "_" {
					w.params = append(w.params, param{id: id, fn: fn})
					w.unused++
				}
			}
		}
	}

	w.block(n)

	for i := first; i < len(w.params); i++ {
		if p := w.params[i]; !p.used {
			w.unused--

			if !w.isKey(i) {
				w.enter(p.id, w.active.Unused)
				w.leave()
			}
		}
	}

	w.params = w.params[:first]
	w.keys = slices.DeleteFunc(w.keys, func(k key) bool { return k.param >= first })
}

// use notes that the node being visited has an identifier which it does not declare.
func (w *walker) use(id *ast.Ident) {
	if w.unused == 0 {
		return
	}

	for i := range w.params {
		p := &w.params[i]
		if p.used || p.id.Name != id.Name {
			continue
		}

		if p.hidden && !w.means(id, p) {
			continue
		}

		// The value of a key often has its name, and then what the literal is does not matter.
		if pair, ok := w.stack[len(w.stack)-1].(*ast.KeyValueExpr); ok && pair.Key == ast.Expr(id) {
			lit := w.stack[len(w.stack)-rules.Grandparent].(*ast.CompositeLit)
			w.keys = append(w.keys, key{i, lit.Type})
		} else {
			p.used = true
			w.unused--
		}

		return
	}
}

// means reports whether an identifier with the name of a parameter is it.
func (w *walker) means(id *ast.Ident, p *param) bool {
	_, at := scope.Find(w.stack, id)

	return w.stack[at] == p.fn && !scope.IsReplaced(p.fn, id)
}

// isKey reports whether a parameter is a key of a map or a list.
func (w *walker) isKey(param int) bool {
	types := scope.Types{Runner: w.runner}

	return slices.ContainsFunc(w.keys, func(k key) bool {
		if k.param != param {
			return false
		}

		_, isStruct := types.Underlying(k.of).(*ast.StructType)

		return !isStruct
	})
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
			w.names(s.Names)
			w.expr(s.Type)
			w.exprs(s.Values)
			w.leave()
		case *ast.TypeSpec:
			w.enter(s, w.active.TypeSpec)
			w.name(s.Name)
			w.fields(s.TypeParams)
			w.expr(s.Type)
			w.leave()
		case *ast.ImportSpec:
			w.enter(s, w.active.ImportSpec)
			w.name(s.Name)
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
	w.enter(n, w.active.FuncType)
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
		w.enter(field, nil)
		w.names(field.Names)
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
//
//serenity:ignore max-func-lines: one case per kind of node
func (w *walker) expr(expr ast.Expr) {
	switch n := expr.(type) {
	case nil:
		return

	case *ast.Ident:
		w.use(n)
		return

	case *ast.BasicLit:
		w.literal(n)
		return

	case *ast.SelectorExpr:
		if id, ok := n.X.(*ast.Ident); ok {
			w.use(id)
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
		w.enter(n, w.active.UnaryExpr)
		w.expr(n.X)

	case *ast.StarExpr:
		w.enter(n, nil)
		w.expr(n.X)

	case *ast.ParenExpr:
		w.enter(n, nil)
		w.expr(n.X)

	case *ast.CompositeLit:
		w.enter(n, w.active.CompositeLit)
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
		w.enter(n, w.active.TypeAssertExpr)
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
		w.enter(n, w.active.StructType)
		w.fields(n.Fields)

	case *ast.InterfaceType:
		w.enter(n, w.active.InterfaceType)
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
//
//serenity:ignore max-func-lines: one case per kind of node
func (w *walker) stmt(stmt ast.Stmt) {
	switch n := stmt.(type) {
	case *ast.ExprStmt:
		w.enter(n, nil)
		w.expr(n.X)

	case *ast.AssignStmt:
		w.enter(n, w.active.AssignStmt)

		if n.Tok == token.DEFINE {
			for _, e := range n.Lhs {
				w.defined(e)
			}
		} else {
			w.exprs(n.Lhs)
		}

		w.exprs(n.Rhs)

	case *ast.IfStmt:
		w.enter(n, w.active.IfStmt)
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

		if n.Tok == token.DEFINE {
			w.defined(n.Key)
			w.defined(n.Value)
		} else {
			w.expr(n.Key)
			w.expr(n.Value)
		}

		w.expr(n.X)
		w.block(n.Body)
		w.runner.LoopDepth--

	case *ast.CaseClause:
		w.enter(n, w.active.CaseClause)
		w.exprs(n.List)
		w.stmts(n.Body)

	case *ast.SwitchStmt:
		w.enter(n, w.active.SwitchStmt)
		w.stmt(n.Init)
		w.expr(n.Tag)
		w.block(n.Body)

	case *ast.TypeSwitchStmt:
		w.enter(n, w.active.TypeSwitchStmt)
		w.stmt(n.Init)
		w.stmt(n.Assign)
		w.block(n.Body)

	case *ast.SelectStmt:
		w.enter(n, w.active.SelectStmt)
		w.block(n.Body)

	case *ast.CommClause:
		w.enter(n, w.active.CommClause)
		w.stmt(n.Comm)
		w.stmts(n.Body)

	case *ast.DeclStmt:
		w.enter(n, nil)
		w.decl(n.Decl)

	case *ast.DeferStmt:
		w.enter(n, w.active.DeferStmt)
		w.call(n.Call)

	case *ast.GoStmt:
		w.enter(n, w.active.GoStmt)
		w.call(n.Call)

	case *ast.IncDecStmt:
		w.enter(n, w.active.IncDecStmt)
		w.expr(n.X)

	case *ast.SendStmt:
		w.enter(n, nil)
		w.expr(n.Chan)
		w.expr(n.Value)

	case *ast.LabeledStmt:
		w.enter(n, nil)
		w.stmt(n.Stmt)

	case *ast.BranchStmt:
		w.enter(n, w.active.BranchStmt)

	default: // nil and *ast.EmptyStmt
		return
	}

	w.leave()
}
