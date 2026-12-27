package linter

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/parallel"
	"github.com/serenitysz/serenity/internal/rules"
)

// packageCandidate is a package-level variable that could be a constant for all that its file
// shows. The rest of the package may change it.
type packageCandidate struct {
	constCand

	line, column uint32
}

// fileCandidates returns the variables of the runner's file that could be constants. Those at
// package level come apart too, since any file of the package can change them.
func fileCandidates(runner *rules.Runner) (map[*ast.Ident]struct{}, []packageCandidate) {
	w := constWalker{}
	w.collectPackageCandidates(runner.File)
	w.walkFile(runner.File, runner.Src)

	if len(w.cands) == 0 {
		return nil, nil
	}

	var atPackageLevel []packageCandidate

	found := make(map[*ast.Ident]struct{}, len(w.cands))

	for i := range w.cands {
		c := &w.cands[i]

		// No constant can have the type of an interface: var boxed any = 5.
		if !c.allows(c.uses) || isInterfaceType(runner, c.typ) {
			continue
		}

		found[c.ident] = struct{}{}

		if c.packageLevel {
			pos := runner.TokenFile().PositionFor(c.ident.Pos(), false)
			atPackageLevel = append(atPackageLevel, packageCandidate{
				constCand: *c, line: uint32(pos.Line), column: uint32(pos.Column),
			})
		}
	}

	return found, atPackageLevel
}

// withIssue returns the candidates that have an issue: the rule may be off for the file.
func withIssue(candidates []packageCandidate, issues []rules.Issue) []packageCandidate {
	return slices.DeleteFunc(candidates, func(c packageCandidate) bool {
		return !slices.ContainsFunc(issues, c.reported)
	})
}

func (c *packageCandidate) reported(issue rules.Issue) bool {
	return issue.ID == rules.AlwaysPreferConstID && issue.Line == c.line && issue.Column == c.column
}

// settle decides about the candidates that waited for the rest of the package, once every file is
// linted. It can run again after files changed.
func (l *Linter) settle(p *pkg) {
	p.others = nil

	var names []string

	for _, f := range p.files {
		for i := range f.waiting {
			names = append(names, f.waiting[i].ident.Name)
		}
	}

	if len(names) == 0 {
		return
	}

	slices.Sort(names)
	names = slices.Compact(names)

	uses := l.usesInOtherFiles(p, names)
	for name := range l.linknames(p) {
		uses[name] |= usedChanged
	}

	// Only the names that are left need the files that the run leaves out.
	names = slices.DeleteFunc(names, func(name string) bool { return uses[name]&usedChanged != 0 })

	for _, name := range l.usedOutside(p, names) {
		uses[name] |= usedChanged
	}

	for _, f := range p.files {
		if len(f.waiting) == 0 {
			continue
		}

		found := slices.Clone(f.found)

		for i := range f.waiting {
			if c := &f.waiting[i]; !c.allows(c.uses | uses[c.ident.Name]) {
				found = slices.DeleteFunc(found, c.reported)
			}
		}

		f.settle(found)
		p.first.add(f.path, len(f.issues))
	}
}

// usedOutside returns the names that a file that is not linted uses: a generated one, or one of
// the directory that the run leaves out. None of them is parsed, so any use may change a variable.
func (l *Linter) usedOutside(p *pkg, names []string) (used []string) {
	if len(names) == 0 {
		return nil
	}

	set := newWordSet(names)

	paths := make([]string, len(p.files))
	for i, f := range p.files {
		paths[i] = f.path

		if !l.read(p, i) && f.generated {
			used = append(used, set.in(f.src)...)
		}
	}

	p.others = readOtherFiles(paths)
	if p.others.incomplete {
		return names
	}

	for _, input := range p.others.inputs {
		if isAssembly(input.Path) {
			used = append(used, set.inAssembly(input.Src)...)
		} else {
			used = append(used, set.in(input.Src)...)
		}
	}

	return used
}

// usesInOtherFiles returns how the files that do not declare a candidate use its name.
func (l *Linter) usesInOtherFiles(p *pkg, names []string) map[string]constUse {
	set := newWordSet(names)
	w := constWalker{pkgNames: make(map[string]struct{}, len(names)), pkgUses: make(map[string]constUse, len(names))}

	for _, name := range names {
		w.pkgNames[name] = struct{}{}
	}

	used := make([][]string, len(p.files))

	// The other workers have nothing left to do when the largest package comes last, as in the
	// standard library.
	parallel.For(l.searchers(p), len(p.files), func(i int) {
		if f := p.files[i]; l.read(p, i) && !f.broken {
			// In a file that declares one of the names, it means that declaration.
			used[i] = slices.DeleteFunc(set.in(f.src), f.declaresCandidate)
		}
	})

	for i, names := range used {
		if len(names) == 0 {
			continue
		}

		if tree, src := l.excerpt(p, i, names); tree != nil {
			w.walkFile(tree, src)
		}
	}

	return w.pkgUses
}

// searchers is how many goroutines search the text of the package: one unless it is large.
func (l *Linter) searchers(p *pkg) int {
	const largePackage = 1 << 20

	size := 0
	for _, f := range p.files {
		size += len(f.src)
	}

	if size < largePackage {
		return 1
	}

	return l.Workers
}

func (f *file) declaresCandidate(name string) bool {
	return slices.ContainsFunc(f.waiting, func(c packageCandidate) bool { return c.ident.Name == name })
}

// excerpt returns the declarations of file i that have one of the names, parsed again as a file of
// their own, and its text. In the standard library that is one byte of each 250.
func (l *Linter) excerpt(p *pkg, i int, names []string) (*ast.File, []byte) {
	f := p.files[i]
	if !f.linted {
		return l.parsed(p, i), f.src
	}

	src := []byte("package p\n")

	for _, decl := range f.decls {
		text := f.src[decl.start:decl.end]
		if slices.ContainsFunc(names, func(name string) bool { return indexWord(text, []byte(name)) >= 0 }) {
			src = append(append(src, text...), '\n')
		}
	}

	tree, err := parser.ParseFile(token.NewFileSet(), f.path, src, parser.SkipObjectResolution)
	if err != nil {
		return l.parsed(p, i), f.src
	}

	return tree, src
}

var linknameDirective = []byte("//go:linkname ")

// linknames returns the names that a //go:linkname comment gives other packages access to. The
// compiler accepts it only in a file that imports unsafe.
func (l *Linter) linknames(p *pkg) map[string]struct{} {
	names := map[string]struct{}{}

	for i, f := range p.files {
		if !l.read(p, i) || f.broken {
			continue
		}

		_, rest, found := bytes.Cut(f.src, linknameDirective)
		if !found || !l.importsUnsafe(p, i) {
			continue
		}

		for found {
			line, _, _ := bytes.Cut(rest, lineBreak)
			if fields := bytes.Fields(line); len(fields) > 0 {
				names[string(fields[0])] = struct{}{}
			}

			_, rest, found = bytes.Cut(rest, linknameDirective)
		}
	}

	return names
}

func (l *Linter) importsUnsafe(p *pkg, i int) bool {
	if f := p.files[i]; f.linted {
		return f.importsUnsafe
	}

	tree := l.parsed(p, i)

	return tree != nil && importsUnsafe(tree)
}
