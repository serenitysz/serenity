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
	"slices"
	"strings"
	"sync"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/parallel"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/imports"
	"github.com/serenitysz/serenity/internal/writefile"
)

// maxFixPasses is how many times a run fixes a package: a fix can make room for another, and two
// rules that undo each other would go on forever.
const maxFixPasses = 10

// fixedFile is what a file that fixes rewrote keeps between passes.
type fixedFile struct {
	original []byte
	issues   []rules.Issue // the fixed ones, where each pass found them
	// wasFormatted reports whether original is as gofmt has it.
	wasFormatted func() bool
}

func (l *Linter) newFixedFile(src []byte) *fixedFile {
	return &fixedFile{original: src, wasFormatted: sync.OnceValue(func() bool {
		fset := token.NewFileSet()

		file, err := parser.ParseFile(fset, "", src, l.ParseMode)
		if err != nil {
			return false
		}

		text, err := formatted(fset, file)

		return err == nil && bytes.Equal(text, src)
	})}
}

// applyFixes rewrites the files of p that have an issue this run fixes, until no fix is left. The
// issues of the files are then those of what is on disk, with an error too.
func (l *Linter) applyFixes(p *pkg) error {
	before := slices.Clone(p.files)

	for pass := 1; ; pass++ {
		changed := l.toFix(p)
		if len(changed) == 0 {
			break
		}

		if pass > maxFixPasses {
			l.warnUnsettled(p, changed)
			break
		}

		if err := l.fixPass(p, changed); err != nil {
			copy(p.files, before)
			return err // @serenity-ignore no-unwrapped-errors: they are CLI errors already
		}

		l.countPass(pass)
	}

	return p.writeFixes(before)
}

// toFix returns the files that have an issue this run fixes. When none is left, it lints the files again whose
// issues the others decide: a fix in one can solve an issue of another, or bring one.
func (l *Linter) toFix(p *pkg) (files []int) {
	for {
		for i, f := range p.files {
			if slices.ContainsFunc(f.issues, l.fixes) {
				files = append(files, i)
			}
		}

		if len(files) > 0 || !p.changed {
			return files
		}

		var again []int

		for i, f := range p.files {
			if f.depends && len(p.files) > 1 {
				again = append(again, i)
			}
		}

		p.changed = false

		parallel.For(l.Workers, len(again), func(k int) { l.lintFile(p, again[k]) })
		l.settle(p)
		l.markOld(p)
	}
}

// fixPass applies the fixes of the changed files, and lints these again.
func (l *Linter) fixPass(p *pkg, changed []int) error {
	parsed := make([]parsedFile, len(changed))
	errs := make([]error, len(changed))
	each := func(fn func(k int)) { parallel.For(l.Workers, len(changed), fn) }

	each(func(k int) { parsed[k], errs[k] = l.fixFile(p, changed[k]) })

	if err := errors.Join(errs...); err != nil {
		return err
	}

	// All at once: linting one can look a declaration up in the others.
	for k, i := range changed {
		p.files[i] = parsed[k].file
	}

	p.forget()

	each(func(k int) { l.lintTree(p, changed[k], parsed[k]) })

	l.settle(p)
	l.markOld(p)

	return nil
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

func (l *Linter) warnUnsettled(p *pkg, files []int) {
	for _, i := range files {
		var names []string

		for _, issue := range p.files[i].issues {
			if l.fixes(issue) {
				names = append(names, rules.GetRuleName(issue.ID))
			}
		}

		slices.Sort(names)

		render.Warnf("%s  stopped fixing it after %d passes, as these rules keep finding more: %s",
			p.files[i].path, maxFixPasses, strings.Join(slices.Compact(names), ", "))
	}
}

// writeFixes writes the fixed files. One that it cannot write goes back to what it was before.
func (p *pkg) writeFixes(before []*file) error {
	var errs []error

	for i, f := range p.files {
		if f.fix == nil {
			continue
		}

		if err := writeFix(f); err != nil {
			errs = append(errs, err)
			p.files[i] = before[i]
		} else if p.inputs != nil {
			errs = append(errs, p.inputs[i].refresh(f.src))
		}
	}

	return errors.Join(errs...)
}

// writeFix writes a fixed file. One that something else changed since it was read stays as it is now: the
// fixes are for the text that was read.
func writeFix(f *file) error {
	now, err := readfile.File(f.path)
	defer readfile.Free(now)

	switch {
	case err == nil && bytes.Equal(now, f.src):
		return nil // through a link to it
	case err != nil || !bytes.Equal(now, f.fix.original):
		return exception.InternalError("%q changed while it was being fixed, so it stays as it is", f.path)
	}

	if err := writefile.Replace(f.path, now, f.src); err != nil {
		return exception.InternalError("could not write the fixes of %q: %w", f.path, errors.Unwrap(err))
	}

	return nil
}

// fixes reports whether this run fixes issue.
func (l *Linter) fixes(issue rules.Issue) bool {
	return issue.IsFixable() && issue.Flags&rules.IssueOldFlag == 0 && (l.Unsafe || !issue.RequiresUnsafeFix())
}

// parsedFile is a file ready to be linted.
type parsedFile struct {
	file   *file
	active *ActiveRules
	fset   *token.FileSet
	tree   *ast.File
}

// fixFile applies the fixes of file i, all those that do not touch each other, and parses the
// result. The rest wait for the next pass.
//
// Only what the edits replace changes. But a file that was as gofmt has it stays so: a shorter
// line can leave the comments around it out of line.
func (l *Linter) fixFile(p *pkg, i int) (parsedFile, error) {
	if !l.read(p, i) {
		return parsedFile{}, exception.InternalError("could not read %q to fix it: %w", p.files[i].path, p.files[i].err)
	}

	f := p.files[i]
	path, fix := f.path, f.fix

	if fix == nil {
		fix = l.newFixedFile(f.src)
	}

	edits, applied := l.chooseFixes(f.issues)
	src, fset, tree, err := l.parseChanged(path, rules.ApplyEdits(f.src, edits), fix.wasFormatted)

	// Two fixes can each take one of the last uses of a package away, so only what they leave tells.
	lost := func(name string) bool {
		return slices.ContainsFunc(edits, func(e *rules.Edit) bool {
			return bytes.Contains(f.src[e.Start:e.End], []byte(name))
		})
	}

	for err == nil {
		unused := imports.Unused(&rules.Runner{File: tree, Fset: fset, Src: src}, lost)
		if unused == nil {
			break
		}

		src, fset, tree, err = l.parseChanged(path, rules.ApplyEdits(src, []*rules.Edit{unused}), fix.wasFormatted)
	}

	if err != nil {
		return parsedFile{}, err
	}

	fix.issues = append(fix.issues, applied...)
	next := &file{path: path, index: f.index, src: src, fix: fix}
	next.reading.Do(func() {}) // src is what it would read

	return parsedFile{next, l.rulesFor(p.job.place, path), fset, tree}, nil
}

// Format returns what a change leaves of a file as gofmt has it, if the file was so before.
func (l *Linter) Format(path string, before, after []byte) ([]byte, error) {
	src, _, _, err := l.parseChanged(path, after, l.newFixedFile(before).wasFormatted)

	return src, err
}

// parseChanged parses what a change leaves of a file, once it is as gofmt has it if the file was so
// before.
func (l *Linter) parseChanged(
	path string, src []byte, wasFormatted func() bool,
) ([]byte, *token.FileSet, *ast.File, error) {
	fset := token.NewFileSet()

	tree, err := parser.ParseFile(fset, path, src, l.ParseMode)
	if err != nil {
		return nil, nil, nil, exception.InternalError("the changes leave %q invalid, so it stays as it is: %w", path, err)
	}

	text, err := formatted(fset, tree)
	if err != nil {
		return nil, nil, nil, exception.InternalError("could not format %q after changing it: %w", path, err)
	}

	if !bytes.Equal(text, src) && wasFormatted() {
		src, fset = text, token.NewFileSet()

		if tree, err = parser.ParseFile(fset, path, src, l.ParseMode); err != nil {
			return nil, nil, nil, exception.InternalError("gofmt leaves %q invalid, so it stays as it is: %w", path, err)
		}
	}

	return src, fset, tree, nil
}

// chooseFixes returns the edits of the fixes that can be applied together, in order, and their
// issues, marked as fixed. Of two that touch, the one that ends first goes in, which is the inner
// one of a chain, and leaves room for the most. An edit that two fixes share, such as the import
// that both need, goes in once.
func (l *Linter) chooseFixes(issues []rules.Issue) (edits []*rules.Edit, applied []rules.Issue) {
	todo := slices.DeleteFunc(slices.Clone(issues), func(issue rules.Issue) bool { return !l.fixes(issue) })
	slices.SortStableFunc(todo, func(a, b rules.Issue) int { return cmp.Compare(a.Fix.End, b.Fix.End) })

next:
	for _, issue := range todo {
		added := edits

		for e := issue.Fix; e != nil; e = e.Next {
			if slices.Contains(edits, e) {
				continue
			}

			if slices.ContainsFunc(edits, e.Touches) {
				continue next
			}

			added = append(added, e)
		}

		edits = added
		issue.Flags |= rules.IssueFixedFlags
		applied = append(applied, issue)
	}

	slices.SortStableFunc(edits, func(a, b *rules.Edit) int { return cmp.Compare(a.Start, b.Start) })
	rules.SortByPosition(applied)

	return edits, applied
}

// formatted returns the text of a file as gofmt has it.
func formatted(fset *token.FileSet, file *ast.File) ([]byte, error) {
	var buf bytes.Buffer

	buf.Grow(fset.File(file.Package).Size() + bytes.MinRead)

	err := formatFile(&buf, fset, file)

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
