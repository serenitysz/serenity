package linter

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"iter"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"

	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/naming"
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

	// others are the files, not of the run, that the issues depend on. Nil when they do not: see
	// othersOf.
	others        *otherFiles
	readingOthers sync.Once
	// searches has a *search for each name that a rule asked about.
	searches sync.Map
	// lockTypes are the types that locks tells about, once a rule asks.
	lockTypes    []string
	findingLocks sync.Once
	// twins are the names of functions that differ only in capital letters, once a rule asks.
	twins        []string
	findingTwins sync.Once
	// goMinor is the version of Go that the issues depend on, or 0 when no rule asked for it: see goVersions.
	goMinor atomic.Int32
	// texts are what the files of its folder had, by path, when it is an old version: nil for one that
	// was not there. The others are the same now.
	texts map[string][]byte
	// before is where the package had issues before the changes, in each branch of a merge. Nil until
	// markOld needs it.
	before [][]spot

	next, left atomic.Int64 // the file to lint next, and how many are not done
	// changed is set when a fix changed a file, until those that depend on others are linted again.
	changed bool
}

// forget drops what the rules found in the texts of the files, as fixes changed some of them.
func (p *pkg) forget() {
	p.changed = true
	p.searches.Clear()
	p.lockTypes, p.findingLocks = nil, sync.Once{}
	p.twins, p.findingTwins = nil, sync.Once{}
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

	outlining sync.Once
	short     []byte // see outline
	parsing   sync.Once
	tree      *ast.File // see parsed
	heading   sync.Once
	header    *ast.File // see yieldHeader

	// The rest is what linting it leaves.

	issues []rules.Issue // sorted by position
	outcome
	// broken is set when it could not be read or does not parse, and skipped when the limit of the
	// run leaves it out.
	broken  bool
	skipped bool
	linted  bool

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

// outcome is what linting a file comes to, besides its issues.
type outcome struct {
	suppressed int        // how many more issues its comments suppress
	days       rules.Days // on which it has these issues
	depends    bool       // whether a rule looked at the rest of the package for them
}

// span32 is a stretch of a file.
type span32 struct{ start, end uint32 }

// newPackage returns the package of the files at paths, which are all or some of those of job.
func newPackage(job *packageJob, paths []string) *pkg {
	p := &pkg{job: job, files: make([]*file, len(paths))}
	files := make([]file, len(paths))
	index := 0

	for i, path := range paths {
		for job.files[index] != path {
			index++
		}

		files[i].path, files[i].index = path, index
		p.files[i] = &files[i]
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
			f.src, f.err = readfile.File(f.path)
		}

		f.generated = f.err == nil && !p.job.lintGenerated && isGenerated(f.src)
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
		for _, src := range [][]byte{f.outline(), f.src} {
			if tree, err := parser.ParseFile(token.NewFileSet(), f.path, src, parser.SkipObjectResolution); err == nil {
				f.tree = tree
				return
			}
		}
	})

	return f.tree
}

// outline returns the source without its comments and what its functions do. That is most of it, and nothing asks
// the rest of a package for it.
func (f *file) outline() []byte {
	f.outlining.Do(func() { f.short = outline(f.src) })

	return f.short
}

// outline leaves out the lines of a body as gofmt writes it: all are blank or start with a tab, up to the one of
// the closing brace. Other functions stay as they are, and so do comments that do not start their line.
func outline(src []byte) []byte {
	const (
		none  = -1
		share = 2 // what is left of most files is less than half
	)

	short := make([]byte, 0, len(src)/share)
	body := none // where the one around a line starts

	for kept, at := 0, 0; ; {
		length := bytes.IndexByte(src[at:], '\n') + 1
		if length == 0 {
			return append(short, src[kept:]...)
		}

		line := src[at : at+length]

		switch {
		case body != none && line[0] == '}':
			short = append(short, src[kept:body]...)
			kept, body = at, none
		case body == none || line[0] != '\t' && line[0] != '\n':
			body = none

			if startsBody(line) {
				body = at + length
			} else if bytes.HasPrefix(line, []byte("//")) {
				short = append(short, src[kept:at]...)
				kept = at + length
			}
		}

		at += length
	}
}

// startsBody reports whether a line is the last one of a signature.
func startsBody(line []byte) bool {
	return (line[0] == ')' || bytes.HasPrefix(line, []byte("func "))) && bytes.HasSuffix(line, []byte(" {\n")) &&
		!bytes.HasSuffix(line, []byte("struct {\n")) && !bytes.HasSuffix(line, []byte("interface {\n"))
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

			for n := 0; ; n++ {
				i := l.fileDeclaring(p, name, n)
				if i < 0 {
					return
				}

				if i == own {
					continue
				}

				if other := l.parsed(p, i); other != nil && !yield(other) {
					return
				}
			}
		}
	}
}

// search is what is known of where a package declares a name.
type search struct {
	mu    sync.Mutex
	found []int // the files that may declare it
	next  int   // the first one that nobody looked at
}

// fileDeclaring returns the index of a file that may declare a name, after n others, or -1.
func (l *Linter) fileDeclaring(p *pkg, name string, n int) int {
	known, _ := p.searches.LoadOrStore(name, &search{})
	s := known.(*search)

	s.mu.Lock()
	defer s.mu.Unlock()

	for ; n >= len(s.found) && s.next < len(p.files); s.next++ {
		if l.read(p, s.next) && mayDeclare(p.files[s.next].outline(), []byte(name)) {
			s.found = append(s.found, s.next)
		}
	}

	if n >= len(s.found) {
		return -1
	}

	return s.found[n]
}

// defers returns the function that tells the rules for file own whether the package may defer another one.
func (l *Linter) defers(p *pkg, own int) func(name string) bool {
	return func(name string) bool {
		p.files[own].depends = true

		for i, f := range p.files {
			if l.read(p, i); mayDefer(f.src, []byte(name)) {
				return true
			}
		}

		return slices.ContainsFunc(l.othersOf(p).inputs, func(other packageInput) bool {
			return mayDefer(other.Src, []byte(name))
		})
	}
}

// mayDefer reports whether src has a function in a line with a defer, or as a value.
func mayDefer(src, name []byte) bool {
	for from := 0; ; from += len(name) {
		i := indexWord(src[from:], name)
		if i < 0 {
			return false
		}

		from += i
		line, after := src[bytes.LastIndexByte(src[:from], '\n')+1:from], src[from+len(name):]

		if bytes.Contains(line, []byte("//")) {
			continue
		}

		// The defer of a chain of calls can be on a line above.
		isChained := bytes.HasSuffix(bytes.TrimRight(src[:from], blanks+"\n"), []byte(".")) && len(bytes.TrimSpace(line)) == 0

		if isChained || !bytes.HasPrefix(after, []byte("(")) || bytes.Contains(line, []byte("defer ")) {
			return true
		}
	}
}

// twinsIn returns the function that tells the rules which names of functions the package has twice, but for
// capital letters. A rule that finds one looks for its declaration, and then its file depends on the others.
func (l *Linter) twinsIn(p *pkg) func() []string {
	return func() []string {
		p.findingTwins.Do(func() {
			texts := func(of func(f *file) []byte) iter.Seq[[]byte] {
				return func(yield func([]byte) bool) {
					for i, f := range p.files {
						if l.read(p, i) && !yield(of(f)) {
							return
						}
					}
				}
			}

			p.twins = naming.Twins(texts(func(f *file) []byte { return f.src }), texts((*file).outline))
		})

		return p.twins
	}
}

// headersFor yields to the rules for file own, whose tree is given, those of the files in its folder. Most of them stop
// at the first one, so each is read when it is due.
func (l *Linter) headersFor(p *pkg, own int, tree *ast.File) iter.Seq[rules.Header] {
	return func(yield func(rules.Header) bool) {
		p.files[own].depends = true

		doc, named := p.fileNamed("doc.go"), p.fileNamed(tree.Name.Name+".go")
		if named == doc {
			named = -1
		}

		for _, i := range [...]int{doc, named} {
			if i >= 0 && !l.yieldHeader(p, i, yield) {
				return
			}
		}

		for i := range p.files {
			if i != doc && i != named && !l.yieldHeader(p, i, yield) {
				return
			}
		}

		for _, other := range l.othersOf(p).inputs {
			if file := parseHeader(other.Src); file != nil && !yield(rules.Header{File: file, Path: other.Path}) {
				return
			}
		}
	}
}

// yieldHeader yields the header of file i, if it has one, and reports whether to go on.
func (l *Linter) yieldHeader(p *pkg, i int, yield func(rules.Header) bool) bool {
	f, checked := p.files[i], l.read(p, i)

	f.heading.Do(func() {
		if checked || f.generated {
			f.header = parseHeader(f.src)
		}
	})

	return f.header == nil || yield(rules.Header{File: f.header, Path: f.path, Checked: checked})
}

// fileNamed returns the index of the file with a name, or -1.
func (p *pkg) fileNamed(name string) int {
	byName := func(f *file, name string) int { return strings.Compare(filepath.Base(f.path), name) }

	if i, found := slices.BinarySearchFunc(p.files, name, byName); found {
		return i
	}

	return -1
}

// parseHeader returns the syntax tree of a file up to its package clause, or nil when it has none.
func parseHeader(src []byte) *ast.File {
	file, err := parser.ParseFile(token.NewFileSet(), "", src, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		return nil
	}

	return file
}

// locks returns the function that tells the rules for file own whether another file may declare a type with
// something of the packages sync and sync/atomic in it. Finding one with declaring is slow when there is
// none, and nearly no type of a parameter is one.
func (l *Linter) locks(p *pkg, own int) func(name string) bool {
	return func(name string) bool {
		p.files[own].depends = true
		p.findingLocks.Do(func() {
			for i, f := range p.files {
				if l.read(p, i) && bytes.Contains(f.src, []byte(`"sync`)) {
					p.lockTypes = append(p.lockTypes, lockTypes(f.src)...)
				}
			}
		})

		return slices.Contains(p.lockTypes, name)
	}
}

// lockTypes returns what src, as gofmt writes it, calls the structs that mention sync or atomic.
func lockTypes(src []byte) (names []string) {
	for from, at := 0, 0; ; at++ {
		dot := bytes.IndexByte(src[at:], '.')
		if dot < 0 {
			return names
		}

		at += dot
		if !bytes.HasSuffix(src[:at], []byte("sync")) && !bytes.HasSuffix(src[:at], []byte("atomic")) {
			continue
		}

		// A line with only a brace ends the declarations before it.
		before := src[from:at]
		before = before[max(bytes.LastIndex(before, []byte("\n}")), 0):]

		for {
			name, after, found := bytes.Cut(before, []byte(" struct"))
			if !found {
				break
			}

			if bytes.HasSuffix(name, []byte("]")) {
				name = name[:max(bytes.LastIndexByte(name, '['), 0)] // the parameters of the type
			}

			names = append(names, string(name[len(bytes.TrimRightFunc(name, isIdentRune)):]))
			before = after
		}

		from = at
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
		return len(after) > 0 && bytes.IndexByte([]byte("([/"), after[0]) >= 0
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
