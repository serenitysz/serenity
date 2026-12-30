package linter

import (
	"go/ast"
	"go/token"
	"slices"
	"sync"

	"github.com/serenitysz/serenity/internal/rules"
)

// scratch is memory that linting a file takes, and the next one takes again.
type scratch struct {
	issues []rules.Issue
	stack  [nestingHint]ast.Node
	texts  []rules.Text
}

var scratches = sync.Pool{New: func() any { return new(scratch) }}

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
	fset, active := token.NewFileSet(), p.job.rulesFor(f.path)

	// Those of a generated file tell lintTree not to offer fixes.
	comments := active.comments || p.job.lintGenerated && isGenerated(f.src)

	tree, err := l.parseFile(fset, f.path, f.src, comments)
	if err != nil {
		f.fail(p, err)
		return
	}

	l.lintTree(p, i, parsedFile{f, active, fset, tree})
}

func (f *file) fail(p *pkg, err error) {
	f.broken = true
	f.issues = rules.ParseErrorIssues(f.path, err)
	p.first.add(f.path, len(f.issues))
}

// lintTree runs the rules on the syntax tree of file i, without keeping any of it.
func (l *Linter) lintTree(p *pkg, i int, parsed parsedFile) {
	f, active, fset, tree := parsed.file, parsed.active, parsed.fset, parsed.tree
	mem := scratches.Get().(*scratch)
	mem.issues = mem.issues[:0]

	f.linted = true
	f.suppressions = rules.ParseSuppressions(tree, fset, f.src)
	f.fixesNothing = p.job.lintGenerated && ast.IsGenerated(tree)

	runner := rules.Runner{
		File:         tree,
		Src:          f.src,
		Declaring:    l.declaring(p, i, tree),
		Defers:       l.defers(p, i),
		Locks:        l.locks(p, i),
		Headers:      l.headersFor(p, i, tree),
		Twins:        l.twinsIn(p),
		GoMinor:      func() int { return l.goFor(p) &^ ofRoot },
		InRoot:       func() bool { return l.goFor(p)&ofRoot != 0 },
		Fset:         fset,
		Issues:       &mem.issues,
		Stack:        mem.stack[:0],
		Texts:        mem.texts,
		Suppressions: f.suppressions,
	}

	var waiting []packageCandidate
	if active.set.On(constRule) {
		runner.ConstCandidates, waiting = fileCandidates(&runner)
	}

	if p.job.anyConst {
		f.importsUnsafe = importsUnsafe(tree)

		if len(p.files) > 1 {
			f.keepDecls(tree)
		}
	}

	l.runFile(&runner, tree, active)

	long := len(mem.issues) > issuesPerPart

	f.found, f.waiting = nil, withIssue(waiting, mem.issues)
	if len(f.waiting) > 0 {
		f.depends = true
		f.found = slices.Clone(mem.issues)
	} else {
		f.settle(mem.issues, l.today, long)
		p.first.add(f.path, len(f.issues))
	}

	if long {
		mem.issues = nil // few files have so many, and the pool would keep the memory for the others
	}

	mem.texts = runner.Texts
	clear(mem.stack[:]) // it holds the tree
	scratches.Put(mem)
}

// settle sets the issues of the file from those that the rules found. The file has a copy, unless nobody
// else needs found: then it is for the file to keep.
func (f *file) settle(found []rules.Issue, today rules.Day, keep bool) {
	rules.SortByPosition(found)

	f.suppressed, f.days = 0, rules.Days{}

	if f.suppressions != nil {
		found = f.suppressions.Apply(f.path, found, today)
		f.suppressed, f.days = f.suppressions.Hidden, f.suppressions.Days
		rules.SortByPosition(found)
	}

	if f.fixesNothing {
		withholdFixes(found)
	}

	if f.issues = found; !keep {
		f.issues = append(make([]rules.Issue, 0, len(found)), found...)
	}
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

func functionContext(name string, fn *ast.FuncType) rules.FunctionContext {
	return rules.FunctionContext{
		Name:             name,
		HasNamedResults:  hasNamedResults(fn),
		ReturnsOnlyError: returnsOnlyError(fn),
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
