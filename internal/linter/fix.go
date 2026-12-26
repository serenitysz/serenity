package linter

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"maps"
	"os"
	"slices"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

// fixed is a file that fixes rewrote.
type fixed struct {
	index  int // of the file in its package
	issues []rules.Issue
	src    []byte
	file   *ast.File
	sups   []rules.Suppression
}

// applyFixes rewrites the files of pkg that have an issue this run fixes. issues are those of
// the read-only pass, in file order: they tell which files those are, so the others cost no
// more than in a run without fixes.
//
// left are the issues of the files as they are now on disk: a fix can add an import, and
// formatting can move code. all has the fixed issues before them, where they were found.
func (l *Linter) applyFixes(pkg parsedPackage, issues []rules.Issue) (
	all, left []rules.Issue, done []fixed, err error,
) {
	perFile := make([][]rules.Issue, len(pkg.pkgPaths))

	for i, rest := 0, issues; i < len(perFile); i++ {
		n := 0
		for n < len(rest) && rest[n].Path == pkg.pkgPaths[i] {
			n++
		}

		perFile[i], rest = rest[:n:n], rest[n:]

		if slices.ContainsFunc(perFile[i], l.fixes) {
			done = append(done, fixed{index: i})
		}
	}

	if len(done) == 0 {
		return issues, issues, nil, nil
	}

	errs := make([]error, len(done))

	l.forEachLargestFirst(len(done), func(k int) int { return len(pkg.pkgSrcs[done[k].index]) }, func(k int) {
		errs[k] = l.fixFile(pkg, &done[k])
	})

	for _, err := range errs {
		if err != nil {
			return issues, issues, nil, err
		}
	}

	// A fix that turned out not to apply left its file alone.
	done = slices.DeleteFunc(done, func(f fixed) bool { return f.file == nil })
	for _, f := range done {
		all = append(all, f.issues...)
	}

	left = l.lintFixed(pkg, done, perFile)

	return append(all, left...), left, done, nil
}

// lintFixed returns the issues of was, a package, now that the files in done are fixed. perFile
// has those of each file before. The other files keep theirs, unless a fix changed which of
// their variables could be constants.
func (l *Linter) lintFixed(was parsedPackage, done []fixed, perFile [][]rules.Issue) []rules.Issue {
	pkg := was
	pkg.pkgFiles, pkg.pkgSrcs = slices.Clone(was.pkgFiles), slices.Clone(was.pkgSrcs)
	pkg.suppressions = maps.Clone(was.suppressions)

	for _, f := range done {
		pkg.pkgFiles[f.index], pkg.pkgSrcs[f.index] = f.file, f.src
		pkg.suppressions[pkg.pkgPaths[f.index]] = f.sups
		perFile[f.index] = nil
	}

	params := AnalysisParams{parsedPackage: pkg, rules: l.ActiveRules}
	params.candidates = l.buildConstCandidates(params)

	if !sameCandidates(&was, &params.parsedPackage, done) {
		clear(perFile)
	}

	l.forEachLargestFirst(len(perFile), func(i int) int { return len(pkg.pkgSrcs[i]) }, func(i int) {
		if perFile[i] == nil {
			perFile[i] = l.analyzeFile(params, i, nil)
		}
	})

	return slices.Concat(perFile...)
}

// fixes reports whether this run fixes issue.
func (l *Linter) fixes(issue rules.Issue) bool {
	return issue.IsFixable() && (l.Unsafe || !issue.RequiresUnsafeFix())
}

// fixFile runs the rules on a file again, now with fixes, writes the result and parses it.
func (l *Linter) fixFile(pkg parsedPackage, f *fixed) error {
	path := pkg.pkgPaths[f.index]

	// The printer looks positions up all the time, which is faster in a set of one file. It
	// drops comments the file was parsed without.
	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, path, pkg.pkgSrcs[f.index], l.ParseMode)
	if err != nil {
		return exception.InternalError("could not parse %q again to fix it: %w", path, err)
	}

	runner := rules.Runner{
		File:         file,
		Src:          pkg.pkgSrcs[f.index],
		Package:      pkg.pkgFiles,
		Fset:         fset,
		Cfg:          l.Config,
		Unsafe:       l.Unsafe,
		Issues:       &f.issues,
		Autofix:      true,
		Suppressions: pkg.suppressions[path],
	}

	l.runFile(&runner, file, l.ActiveRules.ForFile(path))
	runner.FinishWalk()

	if !runner.Modified {
		return nil
	}

	f.issues = slices.DeleteFunc(f.issues, func(issue rules.Issue) bool { return !issue.WasFixed() })
	rules.SortByPosition(f.issues)

	var buf bytes.Buffer

	buf.Grow(len(pkg.pkgSrcs[f.index]) + bytes.MinRead)

	if err := formatFile(&buf, fset, file); err != nil {
		return exception.InternalError("could not format %q after applying fixes: %w", path, err)
	}

	f.src = buf.Bytes()

	if err := os.WriteFile(path, f.src, defaultFileMode); err != nil {
		return exception.InternalError("could not write %q after applying fixes: %w", path, err)
	}

	f.file, err = l.parseFile(pkg.fset, path, f.src)
	if err != nil {
		return exception.InternalError("applied fixes left %q invalid: %w", path, err)
	}

	f.sups = rules.ProcessSuppressions(f.file.Comments, pkg.fset, f.file.Decls, f.file.Package)

	return nil
}

const (
	gofmtTabWidth = 8
	// normalizeNumbers is a flag that go/printer defines for go/format and gofmt, and does not
	// export: it writes number literals such as 0XFF in the usual form.
	normalizeNumbers printer.Mode = 1 << 30
)

// gofmt has the settings of go/format.
var gofmt = printer.Config{
	Mode:     printer.UseSpaces | printer.TabIndent | normalizeNumbers,
	Tabwidth: gofmtTabWidth,
}

// formatFile writes file as format.Node does. To sort the imports, that prints every file with
// grouped imports, parses the result and prints it again: here only one that needs it.
func formatFile(buf *bytes.Buffer, fset *token.FileSet, file *ast.File) error {
	if !importsSorted(fset, file) {
		return format.Node(buf, fset, file)
	}

	return gofmt.Fprint(buf, fset, file)
}

// importsSorted reports whether sorting the imports of file would change nothing: in every
// group, each path comes after the one before it.
func importsSorted(fset *token.FileSet, file *ast.File) bool {
	line := func(pos token.Pos) int { return fset.PositionFor(pos, false).Line }

	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			break
		}

		for i := 1; gen.Lparen.IsValid() && i < len(gen.Specs); i++ {
			before, spec := gen.Specs[i-1].(*ast.ImportSpec), gen.Specs[i].(*ast.ImportSpec)

			if rules.ImportPath(before) >= rules.ImportPath(spec) && line(spec.Pos()) <= line(before.End())+1 {
				return false
			}
		}
	}

	return true
}

// sameCandidates reports whether the variables that could be constants are the same in two
// versions of a package, outside the files in done.
func sameCandidates(before, after *parsedPackage, done []fixed) bool {
	elsewhere := func(pkg *parsedPackage) int {
		n := 0

		for ident := range pkg.candidates {
			if !slices.ContainsFunc(done, func(f fixed) bool {
				file := pkg.pkgFiles[f.index]
				return file.FileStart <= ident.Pos() && ident.Pos() < file.FileEnd
			}) {
				n++
			}
		}

		return n
	}

	kept := 0

	for ident := range before.candidates {
		if _, ok := after.candidates[ident]; ok {
			kept++
		}
	}

	return kept == elsewhere(before) && kept == elsewhere(after)
}
