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
	"github.com/serenitysz/serenity/internal/parallel"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

// maxFixPasses is how many times a run fixes a package: a fix can make room for another, and two
// rules that undo each other would go on forever.
const maxFixPasses = 10

const defaultFileMode = os.FileMode(0o644)

// fixedFile is what a file that fixes rewrote keeps between passes.
type fixedFile struct {
	original []byte
	issues   []rules.Issue // the fixed ones, where each pass found them
	// formatted is whether original was as gofmt has it, once checked is set.
	formatted, checked bool
}

// applyFixes rewrites the files of p that have an issue this run fixes, until no fix is left. The
// issues of the files are then those of what is on disk.
func (l *Linter) applyFixes(p *pkg) error {
	for pass := 1; ; pass++ {
		var changed []int

		for i, f := range p.files {
			if slices.ContainsFunc(f.issues, l.fixes) {
				changed = append(changed, i)
			}
		}

		if len(changed) == 0 {
			break
		}

		if pass > maxFixPasses {
			l.warnUnsettled(p, changed)
			break
		}

		if err := l.fixPass(p, changed); err != nil {
			return err // @serenity-ignore error-not-wrapped: they are CLI errors already
		}

		l.countPass(pass)
	}

	return p.writeFixes()
}

// fixPass applies the fixes of the changed files, and lints what the fixes can change.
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

	each(func(k int) { l.lintTree(p, changed[k], parsed[k].fset, parsed[k].tree) })

	// The cache only has the issues of the files, not what those that wait need to settle again.
	if p.known {
		p.known = false

		for i, f := range p.files {
			if !f.linted && p.inputs[i].Waits {
				l.lintFile(p, i)
			}
		}
	}

	l.settle(p)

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

// writeFixes writes the fixed files. One that something else changed since it was read stays as
// it is now: the fixes are for the text that was read.
func (p *pkg) writeFixes() error {
	var errs []error

	for i, f := range p.files {
		if f.fix == nil {
			continue
		}

		if now, err := readfile.Into(nil, f.path); err == nil && !bytes.Equal(now, f.fix.original) {
			errs = append(errs, exception.InternalError("%q changed while it was being fixed, so it stays as it is", f.path))
			continue
		}

		if err := os.WriteFile(f.path, f.src, defaultFileMode); err != nil {
			errs = append(errs, exception.InternalError("could not write %q after applying fixes: %w", f.path, err))
		} else if p.inputs != nil {
			errs = append(errs, p.inputs[i].refresh(f.src))
		}
	}

	return errors.Join(errs...)
}

// fixes reports whether this run fixes issue.
func (l *Linter) fixes(issue rules.Issue) bool {
	return issue.IsFixable() && (l.Unsafe || !issue.RequiresUnsafeFix())
}

// parsedFile is a file ready to be linted.
type parsedFile struct {
	file *file
	fset *token.FileSet
	tree *ast.File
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
		fix = &fixedFile{original: f.src}
	}

	edits, applied := l.chooseFixes(f.issues)
	src := rules.ApplyEdits(f.src, edits)
	fset := token.NewFileSet()

	tree, err := parser.ParseFile(fset, path, src, l.ParseMode)
	if err != nil {
		return parsedFile{}, exception.InternalError("the fixes would leave %q invalid, so it was not changed: %w", path, err)
	}

	text, err := formatted(fset, tree, len(src))
	if err != nil {
		return parsedFile{}, exception.InternalError("could not format %q after applying fixes: %w", path, err)
	}

	if !bytes.Equal(text, src) && fix.wasFormatted(l.ParseMode) {
		src, fset = text, token.NewFileSet()

		if tree, err = parser.ParseFile(fset, path, src, l.ParseMode); err != nil {
			return parsedFile{}, exception.InternalError("formatting would leave %q invalid, so it stays: %w", path, err)
		}
	}

	fix.issues = append(fix.issues, applied...)
	next := &file{path: path, index: f.index, src: src, fix: fix}
	next.reading.Do(func() {}) // src is what it would read

	return parsedFile{file: next, fset: fset, tree: tree}, nil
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
func (f *fixedFile) wasFormatted(mode parser.Mode) bool {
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

// formatted returns the text of a file as gofmt has it, which takes about size bytes.
func formatted(fset *token.FileSet, file *ast.File, size int) ([]byte, error) {
	var buf bytes.Buffer

	buf.Grow(size + bytes.MinRead)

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
