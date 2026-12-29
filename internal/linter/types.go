package linter

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/serenitysz/serenity/internal/rules"
)

// ActiveRules are the rules that check a file, by the kind of node each one looks at.
type ActiveRules struct {
	File           []rules.Rule
	FuncDecl       []rules.Rule
	TypeSpec       []rules.Rule
	ValueSpec      []rules.Rule
	ImportSpec     []rules.Rule
	ReturnStmt     []rules.Rule
	BasicLit       []rules.Rule
	BlockStmt      []rules.Rule
	BinaryExpr     []rules.Rule
	UnaryExpr      []rules.Rule
	AssignStmt     []rules.Rule
	IncDecStmt     []rules.Rule
	DeferStmt      []rules.Rule
	GoStmt         []rules.Rule
	CallExpr       []rules.Rule
	CompositeLit   []rules.Rule
	FuncLit        []rules.Rule
	BranchStmt     []rules.Rule
	FuncType       []rules.Rule
	IfStmt         []rules.Rule
	ForStmt        []rules.Rule
	RangeStmt      []rules.Rule
	SwitchStmt     []rules.Rule
	TypeSwitchStmt []rules.Rule
	SelectStmt     []rules.Rule
	CaseClause     []rules.Rule
	CommClause     []rules.Rule
	StructType     []rules.Rule
	InterfaceType  []rules.Rule
	TypeAssertExpr []rules.Rule
	// Name has those about the names that a declaration gives: an *ast.Ident whose parent declares it.
	// Labels are not among them, nor _ and the dot of an import. They also see a name that a := only gives
	// another value, but what they report there is dropped.
	Name []rules.Rule
	// Unused has those about the parameters and the receivers that a function with a body does not use:
	// an *ast.Ident whose parent is the function. They run after its body.
	Unused []rules.Rule
	// FuncEnd and FileEnd have those that look at a function declaration and at the file again, after all that
	// is in them.
	FuncEnd, FileEnd []rules.Rule

	// comments is set when one of them needs the comments of a file.
	comments bool
	// set is what the rules come from. next has, by override, the rules with it on top, once a file
	// needs them.
	set  rules.RuleSet
	next []atomic.Pointer[ActiveRules]
}

// place is a folder as the patterns of the config see it.
type place struct {
	exclude   rules.Globs // files.exclude
	overrides rules.Globs // the files of linter.overrides
}

// placeOf returns the place of a folder that no walk led to.
func (l *Linter) placeOf(dir string) place {
	names := strings.Split(rules.RelPath(l.Config.Root, dir), "/")
	if names[0] == "." {
		names = nil
	}

	return l.root.enter(names...)
}

// enter returns the place of a folder below, given the names on the way to it.
func (p place) enter(names ...string) place {
	return place{p.exclude.Enter(names...), p.overrides.Enter(names...)}
}

// with returns the rules with those of override i on top.
func (a *ActiveRules) with(i int, over rules.RuleSet) *ActiveRules {
	next := a.next[i].Load()
	if next == nil {
		// Two files may get here at once. Their rules are the same, so either can stay.
		next = newActiveRules(a.set.With(over), len(a.next))
		a.next[i].Store(next)
	}

	return next
}

// rulesFor returns the rules for a file that is in a folder: those of every file, with each override
// that covers it on top.
func (l *Linter) rulesFor(in place, path string) *ActiveRules {
	active := l.active()
	for i := range in.overrides.Matching(filepath.Base(path)) {
		active = active.with(i, l.Config.Linter.Overrides[i].Rules)
	}

	return active
}

// Settings are what a run does with a file.
type Settings struct {
	Rules rules.RuleSet
	// Overrides has the places in linter.overrides of those that cover the file.
	Overrides []int
	// SkippedBy is the key of the config that leaves the file out, such as files.exclude[0], or "".
	SkippedBy string
}

// Settings returns what a run does with the file at path.
func (l *Linter) Settings(path string) Settings {
	here, name := l.placeOf(filepath.Dir(path)), filepath.Base(path)
	s := Settings{Rules: l.rulesFor(here, path).set, Overrides: slices.Collect(here.overrides.Matching(name))}

	switch excluded := slices.Collect(here.exclude.Matching(name)); {
	case bool(l.Config.Linter.Off):
		s.SkippedBy = "linter.use"
	case excluded != nil:
		s.SkippedBy = "files.exclude[" + strconv.Itoa(excluded[0]) + "]"
	case l.tooLarge(path):
		s.SkippedBy = "files.maxSize"
	case !l.lintGenerated:
		if src, err := os.ReadFile(path); err == nil && isGenerated(src) {
			s.SkippedBy = "files.generated"
		}
	}

	return s
}
