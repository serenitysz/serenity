package linter

import (
	"bytes"
	"go/ast"
	"go/token"
	"slices"
)

// buildConstCandidates returns the variables that could be constants: see findConstCandidates.
func (l *Linter) buildConstCandidates(params AnalysisParams) map[*ast.Ident]struct{} {
	candidates, _ := findConstCandidates(params)

	return candidates
}

// findConstCandidates finds variables declared with a literal and never changed afterwards,
// for always-prefer-const.
//
// It resolves names itself, in one walk per file, instead of asking the parser to resolve
// every identifier: the parser's resolution allocates an object and a scope for each
// declaration of the package, and only a handful of names can matter here. The walk keeps
// track of the declarations that may: candidates, and declarations that shadow a candidate's
// name. A name it cannot resolve is a package-level one, possibly declared in another file,
// and a change through it marks every package-level candidate of that name. That also covers
// files of different platforms that each declare the variable.
//
// others are the files of the directory, not in params, that the answer took, if any.
func findConstCandidates(params AnalysisParams) (
	candidates map[*ast.Ident]struct{}, others *otherFiles,
) {
	if params.rules == nil || !params.rules.NeedsConstAnalysis || len(params.pkgFiles) == 0 {
		return nil, nil
	}

	w := constWalker{}

	for _, file := range params.pkgFiles {
		w.collectPackageCandidates(file)
	}

	for i, file := range params.pkgFiles {
		w.walkFile(file, params.pkgSrcs[i])
	}

	if len(w.cands) == 0 {
		return nil, nil
	}

	out := make(map[*ast.Ident]struct{}, len(w.cands))
	linked := linknames(params)

	for i := range w.cands {
		c := &w.cands[i]
		if c.packageLevel {
			c.uses |= w.pkgUses[c.ident.Name]
		}

		if !c.allows(c.uses) {
			continue
		}

		if c.packageLevel {
			// A generated file is not parsed, so any use of the name there may change it.
			if _, ok := linked[c.ident.Name]; ok || usesName(params.generated, c.ident.Name) {
				continue
			}

			if others == nil {
				others = readOtherFiles(params.paths)
			}

			if others.mayUse(c.ident.Name) {
				continue
			}
		}

		// No constant can have the type of an interface: var boxed any = 5.
		if isInterfaceType(params.pkgFiles, c.typ) {
			continue
		}

		out[c.ident] = struct{}{}
	}

	return out, others
}

// constCand is a variable declared with a literal value.
type constCand struct {
	ident        *ast.Ident
	value        *ast.BasicLit
	typ          ast.Expr // as declared, nil without one
	packageLevel bool
	uses         constUse
}

// constDecl is a declaration in scope that may matter: a candidate (cand >= 0) or a name that
// shadows one (cand < 0).
type constDecl struct {
	name  string
	scope int32
	cand  int32
}

type constWalker struct {
	cands []constCand

	// pkgNames holds the names of package-level candidates; pkgUses how unresolved
	// identifiers use them.
	pkgNames map[string]struct{}
	pkgUses  map[string]constUse
	pkgCands map[*ast.Ident]int32

	decls []constDecl
	scope int32

	// fn is the function declaration being walked.
	fn *ast.FuncDecl
}

func (w *constWalker) collectPackageCandidates(file *ast.File) {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}

		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}

			for i, name := range vs.Names {
				// Other packages can assign an exported variable, and the analysis sees one
				// package; the linker's -X flag also sets such variables, but never constants.
				value := literalValue(vs, i)
				if value == nil || name.Name == "_" || name.IsExported() {
					continue
				}

				w.cands = append(w.cands, constCand{ident: name, value: value, typ: vs.Type, packageLevel: true})

				if w.pkgCands == nil {
					w.pkgCands = make(map[*ast.Ident]int32, packageVarsHint)
				}

				w.pkgCands[name] = int32(len(w.cands) - 1)

				if w.pkgNames == nil {
					w.pkgNames = make(map[string]struct{}, packageVarsHint)
				}

				w.pkgNames[name.Name] = struct{}{}
			}
		}
	}
}

// packageVarsHint is how many package-level variables a package usually declares.
const packageVarsHint = 8

// literalValue returns the literal that gives the i-th name of vs its value, or nil.
func literalValue(vs *ast.ValueSpec, i int) *ast.BasicLit {
	if i >= len(vs.Values) {
		return nil
	}

	lit, _ := vs.Values[i].(*ast.BasicLit)

	return lit
}

// isTypeParam reports whether typ is a type parameter of the function being walked, or of its
// receiver: no constant can have such a type.
func (w *constWalker) isTypeParam(typ ast.Expr) bool {
	id, ok := typ.(*ast.Ident)
	if !ok || w.fn == nil {
		return false
	}

	if params := w.fn.Type.TypeParams; params != nil {
		for _, field := range params.List {
			for _, name := range field.Names {
				if name.Name == id.Name {
					return true
				}
			}
		}
	}

	return w.fn.Recv != nil && len(w.fn.Recv.List) > 0 && isReceiverTypeParam(w.fn.Recv.List[0].Type, id.Name)
}

// isReceiverTypeParam reports whether recv, a receiver type such as *Set[K, V], names one of
// its type parameters name.
func isReceiverTypeParam(recv ast.Expr, name string) bool {
	for {
		switch t := recv.(type) {
		case *ast.ParenExpr:
			recv = t.X
		case *ast.StarExpr:
			recv = t.X
		case *ast.IndexExpr:
			id, ok := t.Index.(*ast.Ident)
			return ok && id.Name == name
		case *ast.IndexListExpr:
			return slices.ContainsFunc(t.Indices, func(e ast.Expr) bool {
				id, ok := e.(*ast.Ident)
				return ok && id.Name == name
			})
		default:
			return false
		}
	}
}

func (w *constWalker) isPackageName(name string) bool {
	if w.pkgNames == nil {
		return false
	}

	_, ok := w.pkgNames[name]

	return ok
}

// interesting reports whether a declaration of name may change what a later use of name
// refers to: it shadows a package-level candidate or a declaration already tracked.
func (w *constWalker) interesting(name string) bool {
	if w.isPackageName(name) {
		return true
	}

	for i := range w.decls {
		if w.decls[i].name == name {
			return true
		}
	}

	return false
}

func (w *constWalker) lookup(name string) int {
	for i := len(w.decls) - 1; i >= 0; i-- {
		if w.decls[i].name == name {
			return i
		}
	}

	return -1
}

func (w *constWalker) open() int {
	w.scope++

	return len(w.decls)
}

func (w *constWalker) close(mark int) {
	w.decls = w.decls[:mark]
	w.scope--
}

func (w *constWalker) declare(id *ast.Ident) {
	if id == nil || id.Name == "_" || !w.interesting(id.Name) {
		return
	}

	w.decls = append(w.decls, constDecl{name: id.Name, scope: w.scope, cand: -1})
}

func (w *constWalker) declareCandidate(id *ast.Ident, value *ast.BasicLit, typ ast.Expr) {
	w.cands = append(w.cands, constCand{ident: id, value: value, typ: typ})
	w.decls = append(w.decls, constDecl{name: id.Name, scope: w.scope, cand: int32(len(w.cands) - 1)})
}

// mutate records that id may be changed: assigned, incremented, addressed or used as the
// receiver of a method, which takes its address when the method has a pointer receiver.
func (w *constWalker) mutate(id *ast.Ident) { w.use(id, usedChanged) }

// use records one way id is used.
func (w *constWalker) use(id *ast.Ident, how constUse) {
	if len(w.decls) == 0 && !w.isPackageName(id.Name) {
		return
	}

	if i := w.lookup(id.Name); i >= 0 {
		if c := w.decls[i].cand; c >= 0 {
			w.cands[c].uses |= how
		}

		return
	}

	if w.isPackageName(id.Name) {
		if w.pkgUses == nil {
			w.pkgUses = make(map[string]constUse, packageVarsHint)
		}

		w.pkgUses[id.Name] |= how
	}
}

func (w *constWalker) mutateExpr(expr ast.Expr) {
	if id, ok := expr.(*ast.Ident); ok {
		w.mutate(id)
		return
	}

	w.expr(expr)
}

// canMatter reports whether src, the text of a function or of values, can declare a candidate or
// change one of the package. Searching it takes a fraction of the time of walking its nodes, and
// most functions do neither.
func (w *constWalker) canMatter(src []byte) bool {
	if len(w.pkgNames) > maxNamesToSearch || declaresWithValue(src) {
		return true
	}

	for name := range w.pkgNames {
		if indexWord(src, []byte(name)) >= 0 {
			return true
		}
	}

	return false
}

// declaresWithValue reports whether src may have a var with a literal for a value, from what
// follows each var in its line.
func declaresWithValue(src []byte) bool {
	for {
		i := indexWord(src, varKeyword)
		if i < 0 {
			return false
		}

		src = src[i+len(varKeyword):]
		line, _, _ := bytes.Cut(src, lineBreak)
		names, value, found := bytes.Cut(line, equals)

		switch {
		case !found:
			// A name and a type, as in var x int, unless it goes on in the next lines.
			names = bytes.TrimSpace(names)
			if len(names) == 0 || names[0] == '(' || names[len(names)-1] == '.' || bytes.ContainsAny(names, ",/") {
				return true
			}
		case len(bytes.TrimSpace(value)) == 0 || bytes.ContainsAny(value, "0123456789\"'`,/"):
			return true
		}
	}
}

var (
	varKeyword = []byte("var")
	lineBreak  = []byte("\n")
	equals     = []byte("=")
)

// maxNamesToSearch is how many names are faster to search for than walking the nodes.
const maxNamesToSearch = 8

func (w *constWalker) walkFile(file *ast.File, src []byte) {
	w.decls = w.decls[:0]
	w.scope = 0
	w.declareFileScope(file)

	text := func(from, to token.Pos) []byte { return src[from-file.FileStart : to-file.FileStart] }

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			// Package-level declarations are not scoped: their candidates were collected
			// up front. Only the values can change something.
			for _, spec := range d.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if ok && len(vs.Values) > 0 && w.canMatter(text(vs.Values[0].Pos(), vs.End())) {
					w.exprs(vs.Values)
				}
			}
		case *ast.FuncDecl:
			if d.Body == nil || !w.canMatter(text(d.Pos(), d.End())) {
				continue
			}

			w.fn = d

			mark := w.open()
			w.fields(d.Recv)
			w.fields(d.Type.TypeParams)
			w.fields(d.Type.Params)
			w.fields(d.Type.Results)
			// The body's outermost block is the function block, with the parameters.
			w.stmts(d.Body.List)
			w.close(mark)

			w.fn = nil
		}
	}
}

// declareFileScope puts the file's own package-level declarations of a candidate's name in
// scope, as the parser resolves a file: a change in this file to a name it declares refers to
// that declaration, even when another file (for another platform) declares the name too.
// The first declaration wins, as in the parser.
func (w *constWalker) declareFileScope(file *ast.File) {
	if len(w.pkgNames) == 0 {
		return
	}

	add := func(id *ast.Ident) {
		if id == nil || !w.isPackageName(id.Name) || w.lookup(id.Name) >= 0 {
			return
		}

		cand, ok := w.pkgCands[id]
		if !ok {
			cand = -1
		}

		w.decls = append(w.decls, constDecl{name: id.Name, cand: cand})
	}

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch sp := spec.(type) {
				case *ast.ValueSpec:
					for _, name := range sp.Names {
						add(name)
					}
				case *ast.TypeSpec:
					add(sp.Name)
				}
			}
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name.Name != "init" {
				add(d.Name)
			}
		}
	}
}

func (w *constWalker) fields(list *ast.FieldList) {
	if list == nil {
		return
	}

	for _, field := range list.List {
		for _, name := range field.Names {
			w.declare(name)
		}
	}
}

func (w *constWalker) stmts(list []ast.Stmt) {
	for _, stmt := range list {
		w.stmt(stmt)
	}
}

func (w *constWalker) block(b *ast.BlockStmt) {
	if b == nil {
		return
	}

	mark := w.open()
	w.stmts(b.List)
	w.close(mark)
}

func (w *constWalker) stmt(stmt ast.Stmt) {
	switch s := stmt.(type) {
	case *ast.ExprStmt:
		w.expr(s.X)

	case *ast.AssignStmt:
		w.assign(s)

	case *ast.IncDecStmt:
		w.mutateExpr(s.X)

	case *ast.DeclStmt:
		w.declStmt(s)

	case *ast.BlockStmt:
		w.block(s)

	case *ast.IfStmt:
		w.ifStmt(s)

	case *ast.ForStmt:
		w.forStmt(s)

	case *ast.RangeStmt:
		w.rangeStmt(s)

	case *ast.SwitchStmt:
		w.switchStmt(s)

	case *ast.TypeSwitchStmt:
		w.typeSwitch(s)

	case *ast.SelectStmt:
		w.selectStmt(s)

	case *ast.LabeledStmt:
		w.stmt(s.Stmt)

	case *ast.ReturnStmt:
		w.exprs(s.Results)

	case *ast.GoStmt:
		w.expr(s.Call)

	case *ast.DeferStmt:
		w.expr(s.Call)

	case *ast.SendStmt:
		w.expr(s.Chan)
		w.expr(s.Value)
	}
}

// assign walks an assignment: x := v declares x unless this very scope already has it.
func (w *constWalker) assign(s *ast.AssignStmt) {
	w.exprs(s.Rhs)

	if s.Tok != token.DEFINE {
		for _, lhs := range s.Lhs {
			w.mutateExpr(lhs)
		}

		return
	}

	// x := v declares x, unless x is already declared in this very scope: then it
	// assigns it.
	for _, lhs := range s.Lhs {
		id, ok := lhs.(*ast.Ident)
		if !ok || id.Name == "_" {
			continue
		}

		if i := w.lookup(id.Name); i >= 0 && w.decls[i].scope == w.scope {
			w.mutate(id)
			continue
		}

		w.declare(id)
	}
}

// declStmt walks a var, const or type declaration inside a function.
func (w *constWalker) declStmt(s *ast.DeclStmt) {
	gen, ok := s.Decl.(*ast.GenDecl)
	if !ok {
		return
	}

	for _, spec := range gen.Specs {
		switch sp := spec.(type) {
		case *ast.ValueSpec:
			// A name is in scope from the end of its spec: values first.
			w.exprs(sp.Values)

			for i, name := range sp.Names {
				value := literalValue(sp, i)
				if gen.Tok == token.VAR && name.Name != "_" && value != nil && !w.isTypeParam(sp.Type) {
					w.declareCandidate(name, value, sp.Type)
					continue
				}

				w.declare(name)
			}
		case *ast.TypeSpec:
			w.declare(sp.Name)
		}
	}
}

func (w *constWalker) ifStmt(s *ast.IfStmt) {
	mark := w.open()
	if s.Init != nil {
		w.stmt(s.Init)
	}
	w.expr(s.Cond)
	w.block(s.Body)
	if s.Else != nil {
		w.stmt(s.Else)
	}
	w.close(mark)
}

func (w *constWalker) forStmt(s *ast.ForStmt) {
	mark := w.open()
	if s.Init != nil {
		w.stmt(s.Init)
	}
	w.expr(s.Cond)
	if s.Post != nil {
		w.stmt(s.Post)
	}
	w.block(s.Body)
	w.close(mark)
}

// rangeStmt walks a range loop: k, v := range declares, k, v = range assigns.
func (w *constWalker) rangeStmt(s *ast.RangeStmt) {
	w.expr(s.X)

	mark := w.open()
	switch s.Tok {
	case token.DEFINE:
		if id, ok := s.Key.(*ast.Ident); ok {
			w.declare(id)
		}
		if id, ok := s.Value.(*ast.Ident); ok {
			w.declare(id)
		}
	case token.ASSIGN:
		if s.Key != nil {
			w.mutateExpr(s.Key)
		}
		if s.Value != nil {
			w.mutateExpr(s.Value)
		}
	}
	w.block(s.Body)
	w.close(mark)
}

func (w *constWalker) switchStmt(s *ast.SwitchStmt) {
	mark := w.open()
	if s.Init != nil {
		w.stmt(s.Init)
	}
	w.expr(s.Tag)
	for _, c := range s.Body.List {
		clause := c.(*ast.CaseClause)
		w.exprs(clause.List)

		inner := w.open()
		w.stmts(clause.Body)
		w.close(inner)
	}
	w.close(mark)
}

// typeSwitch walks a type switch, whose symbol is declared anew in each clause.
func (w *constWalker) typeSwitch(s *ast.TypeSwitchStmt) {
	mark := w.open()
	if s.Init != nil {
		w.stmt(s.Init)
	}

	// switch v := x.(type): v is declared anew in each clause.
	var symbol *ast.Ident
	switch a := s.Assign.(type) {
	case *ast.AssignStmt:
		w.exprs(a.Rhs)
		if len(a.Lhs) == 1 {
			symbol, _ = a.Lhs[0].(*ast.Ident)
		}
	case *ast.ExprStmt:
		w.expr(a.X)
	}

	for _, c := range s.Body.List {
		clause := c.(*ast.CaseClause)

		inner := w.open()
		w.declare(symbol)
		w.stmts(clause.Body)
		w.close(inner)
	}
	w.close(mark)
}

func (w *constWalker) selectStmt(s *ast.SelectStmt) {
	for _, c := range s.Body.List {
		clause := c.(*ast.CommClause)

		inner := w.open()
		if clause.Comm != nil {
			w.stmt(clause.Comm)
		}
		w.stmts(clause.Body)
		w.close(inner)
	}
}

func (w *constWalker) exprs(list []ast.Expr) {
	for _, e := range list {
		w.expr(e)
	}
}

// expr walks an expression for the changes it can make: &x, x.f and the bodies of function
// literals. Types cannot change a variable, so they are skipped.
func (w *constWalker) expr(expr ast.Expr) {
	switch e := expr.(type) {
	case nil, *ast.Ident, *ast.BasicLit:

	case *ast.UnaryExpr:
		w.unary(e)

	case *ast.SelectorExpr:
		if id, ok := e.X.(*ast.Ident); ok {
			w.mutate(id)
			return
		}
		w.expr(e.X)

	case *ast.BinaryExpr:
		w.binary(e)
		w.expr(e.X)
		w.expr(e.Y)

	case *ast.CallExpr:
		w.conversion(e)
		w.expr(e.Fun)
		w.exprs(e.Args)

	case *ast.ParenExpr:
		w.expr(e.X)

	case *ast.StarExpr:
		w.expr(e.X)

	case *ast.IndexExpr:
		w.expr(e.X)
		w.expr(e.Index)

	case *ast.IndexListExpr:
		w.expr(e.X)
		w.exprs(e.Indices)

	case *ast.SliceExpr:
		w.exprs([]ast.Expr{e.X, e.Low, e.High, e.Max})

	case *ast.TypeAssertExpr:
		w.expr(e.X)

	case *ast.CompositeLit:
		w.exprs(e.Elts)

	case *ast.KeyValueExpr:
		w.expr(e.Key)
		w.expr(e.Value)

	case *ast.FuncLit:
		w.funcLit(e)
	}
}

// funcLit walks a function literal in a scope of its own, with its parameters declared.
func (w *constWalker) funcLit(e *ast.FuncLit) {
	mark := w.open()
	w.fields(e.Type.Params)
	w.fields(e.Type.Results)
	w.stmts(e.Body.List)
	w.close(mark)
}
