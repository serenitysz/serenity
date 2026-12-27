package linter

import (
	"go/ast"
	"go/token"
	"slices"
	"sync"

	"github.com/serenitysz/serenity/internal/rules"
)

// issueBuffers holds the lists that the files collect their issues in.
var issueBuffers = sync.Pool{New: func() any { return new([]rules.Issue) }}

// lintFile lints file i of p, unless the output no longer needs it.
func (l *Linter) lintFile(p *pkg, i int) {
	f := p.files[i]
	if p.skips(f) {
		return
	}

	if !l.read(p, i) {
		if f.err != nil {
			f.fail(p, f.err)
		}

		return
	}

	// A set of its own: a shared one takes a lock, and a search, for every position.
	fset := token.NewFileSet()

	tree, err := l.parseFile(fset, f.path, f.src)
	if err != nil {
		f.fail(p, err)
		return
	}

	l.lintTree(p, i, fset, tree)
}

func (f *file) fail(p *pkg, err error) {
	f.broken = true
	f.issues = rules.ParseErrorIssues(f.path, err)
	p.first.add(f.path, len(f.issues))
}

// lintTree runs the rules on the syntax tree of file i, without keeping any of it.
func (l *Linter) lintTree(p *pkg, i int, fset *token.FileSet, tree *ast.File) {
	f := p.files[i]
	buffer := issueBuffers.Get().(*[]rules.Issue)
	issues := (*buffer)[:0]

	f.linted = true
	f.lines = fset.File(tree.Package).Lines()
	f.suppressions = rules.ParseSuppressions(tree, fset, f.src)
	f.fixesNothing = l.lintGenerated && ast.IsGenerated(tree)

	active := l.rulesFor(f.path)
	runner := rules.Runner{
		File:         tree,
		Src:          f.src,
		Declaring:    l.declaring(p, i, tree),
		Fset:         fset,
		Issues:       &issues,
		Suppressions: f.suppressions,
		FixFlags:     active.fixFlags,
	}

	var waiting []packageCandidate
	if active.set.On(constRule) {
		runner.ConstCandidates, waiting = fileCandidates(&runner)
	}

	if l.anyConst {
		f.importsUnsafe = importsUnsafe(tree)

		if len(p.files) > 1 {
			f.keepDecls(tree)
		}
	}

	l.runFile(&runner, tree, active)

	f.found, f.waiting = nil, withIssue(waiting, issues)
	if len(f.waiting) > 0 {
		f.depends = true
		f.found = slices.Clone(issues)
	} else {
		f.settle(issues)
		p.first.add(f.path, len(f.issues))
	}

	*buffer = issues
	issueBuffers.Put(buffer)
}

// settle sets the issues of the file from those that the rules found. It keeps no reference to
// found.
func (f *file) settle(found []rules.Issue) {
	rules.SortByPosition(found)

	f.suppressed = 0

	if f.suppressions != nil {
		found = f.suppressions.Apply(f.path, found)
		f.suppressed = f.suppressions.Hidden
		rules.SortByPosition(found)
	}

	if f.fixesNothing {
		withholdFixes(found)
	}

	f.issues = append(make([]rules.Issue, 0, len(found)), found...)
}

// keepDecls keeps what excerpt needs to find a declaration again.
func (f *file) keepDecls(tree *ast.File) {
	f.decls = make([]span32, 0, len(tree.Decls))

	for _, decl := range tree.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.IMPORT {
			continue
		}

		f.decls = append(f.decls, span32{uint32(decl.Pos() - tree.FileStart), uint32(decl.End() - tree.FileStart)})
	}
}

// withholdFixes marks the issues of a generated file as not fixable: whatever generates the
// file would overwrite a fix, so fixes are not applied to it and must not be offered.
func withholdFixes(issues []rules.Issue) {
	for i := range issues {
		issues[i].Flags &^= rules.IssueFixableFlag | rules.IssueUnsafeFixableFlag
		issues[i].Fix = nil
	}
}

func functionContextForDecl(fn *ast.FuncDecl) *rules.FunctionContext {
	name := "anonymous"

	if fn.Name != nil && fn.Name.Name != "" {
		name = fn.Name.Name
	}

	return &rules.FunctionContext{
		Name:             name,
		HasNamedResults:  hasNamedResults(fn.Type),
		ReturnsOnlyError: returnsOnlyError(fn.Type),
	}
}

func functionContextForLit(fn *ast.FuncLit) *rules.FunctionContext {
	return &rules.FunctionContext{
		Name:             "anonymous",
		HasNamedResults:  hasNamedResults(fn.Type),
		ReturnsOnlyError: returnsOnlyError(fn.Type),
	}
}

// returnsOnlyError reports whether a function has exactly one result whose type is the
// predeclared error, as in func() error or func() (err error).
func returnsOnlyError(fnType *ast.FuncType) bool {
	if fnType == nil || fnType.Results == nil || len(fnType.Results.List) != 1 {
		return false
	}

	field := fnType.Results.List[0]
	if len(field.Names) > 1 {
		return false
	}

	ident, ok := field.Type.(*ast.Ident)

	return ok && ident.Name == "error"
}

func hasNamedResults(fnType *ast.FuncType) bool {
	if fnType == nil || fnType.Results == nil {
		return false
	}

	for _, field := range fnType.Results.List {
		if len(field.Names) > 0 {
			return true
		}
	}

	return false
}
