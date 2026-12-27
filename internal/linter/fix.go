package linter

import (
	"bytes"
	"cmp"
	"errors"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

// maxFixPasses is how many times a run fixes a package: a fix can make room for another, and two
// rules that undo each other would go on forever.
const maxFixPasses = 10

// fixed is a file that fixes rewrote.
type fixed struct {
	index    int // of the file in its package
	original []byte
	src      []byte
	file     *ast.File
	sups     *rules.Suppressions
	issues   []rules.Issue // the fixed ones, where each pass found them
	// formatted is whether original was as gofmt has it, once checked is set.
	formatted, checked bool
}

// applyFixes rewrites the files of pkg that have an issue this run fixes, until no fix is left.
// issues are those of the package, in file order.
//
// left are the issues of the files as they are now on disk. all has the fixed ones before them,
// where they were found.
func (l *Linter) applyFixes(pkg *parsedPackage, issues []rules.Issue) (
	all, left []rules.Issue, done []*fixed, err error,
) {
	perFile := issuesByFile(pkg.pkgPaths, issues)
	files := make([]*fixed, len(perFile)) // nil for a file without a fix
	left = issues

	for pass := 1; ; pass++ {
		changed := l.filesToFix(pkg, files, perFile)
		if len(changed) == 0 {
			break
		}

		if pass > maxFixPasses {
			l.warnUnsettled(pkg, changed, perFile)
			break
		}

		errs := make([]error, len(changed))

		l.forEachLargestFirst(len(changed), func(k int) int { return len(changed[k].src) }, func(k int) {
			errs[k] = l.fixFile(pkg, changed[k], perFile[changed[k].index])
		})

		if err := errors.Join(errs...); err != nil {
			return issues, issues, nil, err
		}

		l.countPass(pass)

		left = l.lintFixed(pkg, changed, perFile)
	}

	for _, f := range files {
		if f != nil {
			done = append(done, f)
			all = append(all, f.issues...)
		}
	}

	if len(done) == 0 {
		return issues, issues, nil, nil
	}

	return append(all, left...), left, done, writeFixed(pkg.pkgPaths, done)
}

// issuesByFile splits the issues of a package, which are in the order of its files.
func issuesByFile(paths []string, issues []rules.Issue) [][]rules.Issue {
	perFile := make([][]rules.Issue, len(paths))

	for i, path := range paths {
		n := 0
		for n < len(issues) && issues[n].Path == path {
			n++
		}

		perFile[i], issues = issues[:n:n], issues[n:]
	}

	return perFile
}

// filesToFix returns the files with a fix that this run applies, and adds the new ones to files.
func (l *Linter) filesToFix(pkg *parsedPackage, files []*fixed, perFile [][]rules.Issue) []*fixed {
	var found []*fixed

	for i, issues := range perFile {
		if !slices.ContainsFunc(issues, l.fixes) {
			continue
		}

		if files[i] == nil {
			files[i] = &fixed{index: i, original: pkg.pkgSrcs[i], src: pkg.pkgSrcs[i]}
		}

		found = append(found, files[i])
	}

	return found
}

// countPass keeps the most passes that a package took.
func (l *Linter) countPass(pass int) {
	for {
		most := l.passes.Load()
		if int64(pass) <= most || l.passes.CompareAndSwap(most, int64(pass)) {
			return
		}
	}
}

func (l *Linter) warnUnsettled(pkg *parsedPackage, files []*fixed, perFile [][]rules.Issue) {
	for _, f := range files {
		var names []string

		for _, issue := range perFile[f.index] {
			if l.fixes(issue) {
				names = append(names, rules.GetRuleName(issue.ID))
			}
		}

		slices.Sort(names)

		render.Warnf("%s  stopped fixing it after %d passes, as these rules keep finding more: %s",
			pkg.pkgPaths[f.index], maxFixPasses, strings.Join(slices.Compact(names), ", "))
	}
}

// writeFixed writes the fixed files. One that something else changed since it was read stays as
// it is now: the fixes are for the text that was read.
func writeFixed(paths []string, done []*fixed) error {
	var errs []error

	for _, f := range done {
		path := paths[f.index]

		if now, err := readfile.Into(nil, path); err == nil && !bytes.Equal(now, f.original) {
			errs = append(errs, exception.InternalError("%q changed while it was being fixed, so it stays as it is", path))
			continue
		}

		if err := os.WriteFile(path, f.src, defaultFileMode); err != nil {
			errs = append(errs, exception.InternalError("could not write %q after applying fixes: %w", path, err))
		}
	}

	return errors.Join(errs...)
}

// lintFixed puts the files that changed in pkg and returns the issues of the package. perFile has
// those of each file before. The other files keep theirs, unless a fix changed which of their
// variables could be constants.
func (l *Linter) lintFixed(pkg *parsedPackage, changed []*fixed, perFile [][]rules.Issue) []rules.Issue {
	was := *pkg
	pkg.pkgFiles, pkg.pkgSrcs = slices.Clone(was.pkgFiles), slices.Clone(was.pkgSrcs)
	pkg.pkgSups = slices.Clone(was.pkgSups)

	for _, f := range changed {
		pkg.pkgFiles[f.index], pkg.pkgSrcs[f.index], pkg.pkgSups[f.index] = f.file, f.src, f.sups
		perFile[f.index] = nil
	}

	params := AnalysisParams{parsedPackage: *pkg, rules: l.ActiveRules}
	params.candidates = l.buildConstCandidates(params)
	pkg.candidates = params.candidates

	if !sameCandidates(&was, pkg, changed) {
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

// fixFile applies the fixes of issues to a file, all those that do not touch each other, and
// parses the result. The rest wait for the next pass.
//
// Only what the edits replace changes. But a file that was as gofmt has it stays so: a shorter
// line can leave the comments around it out of line.
func (l *Linter) fixFile(pkg *parsedPackage, f *fixed, issues []rules.Issue) error {
	path := pkg.pkgPaths[f.index]
	edits, applied := l.chooseFixes(issues)
	src := rules.ApplyEdits(f.src, edits)

	file, err := parser.ParseFile(pkg.fset, path, src, l.ParseMode)
	if err != nil {
		return exception.InternalError("the fixes would leave %q invalid, so it was not changed: %w", path, err)
	}

	text, err := formatted(pkg.fset, file, len(src))
	if err != nil {
		return exception.InternalError("could not format %q after applying fixes: %w", path, err)
	}

	if !bytes.Equal(text, src) && f.wasFormatted(l.ParseMode) {
		src = text

		if file, err = parser.ParseFile(pkg.fset, path, src, l.ParseMode); err != nil {
			return exception.InternalError("formatting would leave %q invalid, so it was not changed: %w", path, err)
		}
	}

	f.src, f.file, f.sups = src, file, rules.ParseSuppressions(file, pkg.fset, src)
	f.issues = append(f.issues, applied...)

	return nil
}

// chooseFixes returns the edits of the fixes that can be applied together, in order, and their
// issues, marked as fixed. Of two that touch, the one that ends first goes in, which leaves room
// for the most.
func (l *Linter) chooseFixes(issues []rules.Issue) (edits []*rules.Edit, applied []rules.Issue) {
	for _, issue := range issues {
		if l.fixes(issue) {
			applied = append(applied, issue)
		}
	}

	slices.SortStableFunc(applied, func(a, b rules.Issue) int { return cmp.Compare(fixEnd(a.Fix), fixEnd(b.Fix)) })

	chosen := applied[:0]

	for _, issue := range applied {
		var merged bool
		if edits, merged = mergeFix(edits, issue.Fix); merged {
			issue.Flags |= rules.IssueFixedFlags
			chosen = append(chosen, issue)
		}
	}

	rules.SortByPosition(chosen)

	return edits, chosen
}

func fixEnd(fix *rules.Edit) uint32 {
	end := fix.End
	for e := fix.Next; e != nil; e = e.Next {
		end = max(end, e.End)
	}

	return end
}

// mergeFix adds the edits of a fix to others, which are in order, unless one of them touches
// another. An edit that two fixes share, such as the import that both need, goes in once.
func mergeFix(edits []*rules.Edit, fix *rules.Edit) (merged []*rules.Edit, ok bool) {
	var added []*rules.Edit

	for e := fix; e != nil; e = e.Next {
		same := false

		// The ones that end before e starts cannot touch it, and neither can those after it.
		for i := firstNear(edits, e); i < len(edits) && edits[i].Start <= e.End; i++ {
			if edits[i] == e {
				same = true
			} else if edits[i].Touches(e) {
				return edits, false
			}
		}

		if !same {
			added = append(added, e)
		}
	}

	for _, e := range added {
		// After those that start with it, which are of the same fix.
		at := firstNear(edits, e)
		for at < len(edits) && edits[at].Start <= e.Start {
			at++
		}

		edits = slices.Insert(edits, at, e)
	}

	return edits, true
}

// firstNear returns the index of the first edit that does not end before e starts. The edits do
// not overlap, so their ends are in order too.
func firstNear(edits []*rules.Edit, e *rules.Edit) int {
	i, _ := slices.BinarySearchFunc(edits, e.Start, func(other *rules.Edit, start uint32) int {
		if other.End < start {
			return -1
		}

		return 1
	})

	return i
}

// wasFormatted reports whether the file was as gofmt has it before any fix.
func (f *fixed) wasFormatted(mode parser.Mode) bool {
	if !f.checked {
		f.checked = true
		fset := token.NewFileSet()

		if file, err := parser.ParseFile(fset, "", f.original, mode); err == nil {
			text, err := formatted(fset, file, len(f.original))
			f.formatted = err == nil && bytes.Equal(text, f.original)
		}
	}

	return f.formatted
}

// formatted returns the text of file as gofmt has it, which takes about size bytes.
func formatted(fset *token.FileSet, file *ast.File, size int) ([]byte, error) {
	// The printer looks positions up all the time, which is faster in a set of one file.
	alone := token.NewFileSet()
	alone.AddExistingFiles(fset.File(file.Package))

	var buf bytes.Buffer

	buf.Grow(size + bytes.MinRead)

	err := formatFile(&buf, alone, file)

	return buf.Bytes(), err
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
func sameCandidates(before, after *parsedPackage, done []*fixed) bool {
	elsewhere := func(pkg *parsedPackage) int {
		n := 0

		for ident := range pkg.candidates {
			if !slices.ContainsFunc(done, func(f *fixed) bool {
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
