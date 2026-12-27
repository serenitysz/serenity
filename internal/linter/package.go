package linter

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"iter"
	"slices"
	"sync"
	"sync/atomic"
	"unicode"

	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/rules"
)

// pkg is a package while its files are linted, by any workers that are free.
//
// Each file is read, parsed and linted at once, and leaves behind its issues and the little that
// the package may need of it later. Its syntax tree, ten times as large as its text, goes with it:
// memory follows the number of workers and not the size of the packages.
type pkg struct {
	job   *packageJob
	files []*file // in the order of their paths

	// inputs are the files as the cache knows them, nil when it does not store the package.
	inputs []packageInput
	// known is set when the cache had the issues, and some of them are to be fixed.
	known bool
	first *firstIssues

	// others are the files, not of the run, that the issues depend on. Nil when they do not.
	others *otherFiles
	// texts are what the files of its folder had, by path, when it is an old version: nil for one that
	// was not there. The others are the same now.
	texts map[string][]byte
	// before is where the package had issues before the changes, in each branch of a merge. Nil until
	// markOld needs it.
	before [][]spot

	next, left atomic.Int64 // the file to lint next, and how many are not done
}

// file is one file of a package.
type file struct {
	path  string
	index int // in the files of the job, some of which the run may leave out

	reading sync.Once
	src     []byte // set before it is read when the text is not the one on the disk
	err     error  // it could not be read
	// generated is set for a generated file that the run does not lint.
	generated bool

	parsing sync.Once
	tree    *ast.File // see parsed

	// The rest is what linting it leaves.

	issues []rules.Issue // sorted by position
	// suppressed is how many more its comments suppress.
	suppressed int
	// broken is set when it could not be read or does not parse, and skipped when the limit of the
	// run leaves it out.
	broken  bool
	skipped bool
	linted  bool
	// depends is set when a rule looked at the rest of the package for its issues.
	depends      bool
	lines        []int // the offset of the start of each line
	suppressions *rules.Suppressions
	fixesNothing bool // no fix is offered: it is a generated file

	// decls are the declarations but imports, and importsUnsafe is whether unsafe is one of these.
	decls         []span32
	importsUnsafe bool
	// waiting are the variables whose issue in found the rest of the package decides about.
	waiting []packageCandidate
	found   []rules.Issue

	fix *fixedFile // nil for a file without a fix
}

// span32 is a stretch of a file.
type span32 struct{ start, end uint32 }

// newPackage returns the package of the files at paths, which are all or some of those of job.
func newPackage(job *packageJob, paths []string) *pkg {
	p := &pkg{job: job, files: make([]*file, len(paths))}
	index := 0

	for i, path := range paths {
		for job.files[index] != path {
			index++
		}

		p.files[i] = &file{path: path, index: index}
	}

	p.left.Store(int64(len(paths)))

	return p
}

// read reads file i, unless something did already, and reports whether it can be linted.
func (l *Linter) read(p *pkg, i int) bool {
	f := p.files[i]

	f.reading.Do(func() {
		switch {
		case f.src != nil:
		case p.inputs != nil:
			f.err = loadSourceIntoInput(&p.inputs[i])
			f.src = p.inputs[i].Src
		default:
			f.src, f.err = readfile.Into(nil, f.path)
		}

		f.generated = f.err == nil && !l.lintGenerated && isGenerated(f.src)
	})

	return f.err == nil && !f.generated
}

// parsed returns the syntax tree of file i for the rest of the package, or nil when it has none.
// It is another one than the file is linted with: few packages need any.
func (l *Linter) parsed(p *pkg, i int) *ast.File {
	if !l.read(p, i) {
		return nil
	}

	f := p.files[i]

	f.parsing.Do(func() {
		if tree, err := parser.ParseFile(token.NewFileSet(), f.path, f.src, parser.SkipObjectResolution); err == nil {
			f.tree = tree
		}
	})

	return f.tree
}

// declaring returns the files of the package that may declare a name, at package level or as a
// method: file own, whose tree is given, and then the others.
func (l *Linter) declaring(p *pkg, own int, tree *ast.File) func(name string) iter.Seq[*ast.File] {
	return func(name string) iter.Seq[*ast.File] {
		return func(yield func(*ast.File) bool) {
			if !yield(tree) {
				return
			}

			p.files[own].depends = true

			for i, f := range p.files {
				if i == own || !l.read(p, i) || !mayDeclare(f.src, []byte(name)) {
					continue
				}

				if other := l.parsed(p, i); other != nil && !yield(other) {
					return
				}
			}
		}
	}
}

// mayDeclare reports whether src may declare name at package level, or as a method. It looks at
// what is around the name where it is found, which in most places rules a declaration out: parsing
// a file to know takes much longer.
func mayDeclare(src, name []byte) bool {
	for from := 0; ; from += len(name) {
		i := indexWord(src[from:], name)
		if i < 0 {
			return false
		}

		from += i

		if declaresAt(src[:from], src[from+len(name):]) {
			return true
		}
	}
}

// declaresAt reports whether a name between before and after may be declared there.
func declaresAt(before, after []byte) bool {
	before = bytes.TrimRight(before, blanks)

	// In a list of names, the first one tells.
	for bytes.HasSuffix(before, []byte(",")) {
		list := bytes.TrimRight(before[:len(before)-1], blanks)
		before = bytes.TrimRightFunc(list, isIdentRune)

		if len(before) == len(list) {
			return bytes.HasSuffix(list, []byte("*/")) // or else an argument that is more than a name
		}

		before = bytes.TrimRight(before, blanks)
	}

	if len(before) == 0 {
		return false
	}

	switch before[len(before)-1] {
	case '\n', ';':
		// A type or a value follows a name of a group. A statement can start with one too.
		return len(after) == 0 || bytes.IndexByte([]byte("(.:{+-"), after[0]) < 0
	case ')':
		// After the receiver of a method, and before its parameters.
		after = bytes.TrimLeft(after, blanks+"\n")
		return len(after) > 0 && (after[0] == '(' || after[0] == '/')
	case '(':
		before = bytes.TrimRight(before[:len(before)-1], blanks+"\n") // the first of a group
	}

	return bytes.HasSuffix(before, []byte("*/")) || slices.ContainsFunc(declaringKeywords, func(keyword []byte) bool {
		return bytes.HasSuffix(before, keyword)
	})
}

var declaringKeywords = [][]byte{[]byte("func"), []byte("type"), []byte("var"), []byte("const")}

const blanks = " \t\r"

func isIdentRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// suppressed is how many issues the comments of the files suppress.
func (p *pkg) suppressed() int {
	n := 0
	for _, f := range p.files {
		n += f.suppressed
	}

	return n
}

// skips reports whether the limit of the run leaves a file out. A package that the cache stores is
// linted whole, or not at all.
func (p *pkg) skips(f *file) bool {
	path := f.path
	if p.inputs != nil {
		path = p.files[0].path
	}

	f.skipped = p.first.excludes(path)

	return f.skipped
}

// complete reports whether the cache can store the package. Another run may read or parse a file
// that this one could not.
func (p *pkg) complete() bool {
	return (p.others == nil || !p.others.incomplete) &&
		!slices.ContainsFunc(p.files, func(f *file) bool { return f.broken || f.skipped })
}
