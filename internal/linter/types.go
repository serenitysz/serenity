package linter

import (
	"iter"
	"os"
	"slices"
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

// override is a part of linter.overrides.
type override struct {
	files []rules.Glob
	rules rules.RuleSet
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

// covering yields the overrides that cover the file at path, in order.
func (l *Linter) covering(path string) iter.Seq[int] {
	return func(yield func(int) bool) {
		if len(l.overrides) == 0 {
			return
		}

		segments := strings.Split(rules.RelPath(l.Config.Root, path), "/")
		covers := func(g rules.Glob) bool { return g.Match(segments) }

		for i, over := range l.overrides {
			if slices.ContainsFunc(over.files, covers) && !yield(i) {
				return
			}
		}
	}
}

// rulesFor returns the rules for the file at path: those of every file, with each override that
// covers it on top.
func (l *Linter) rulesFor(path string) *ActiveRules {
	active := l.ActiveRules
	for i := range l.covering(path) {
		active = active.with(i, l.overrides[i].rules)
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
	s := Settings{l.rulesFor(path).set, slices.Collect(l.covering(path)), l.skippedBy(path)}

	if l.Config.Linter.Off {
		s.SkippedBy = "linter.use"
	} else if src, err := os.ReadFile(path); s.SkippedBy == "" && err == nil && !l.lintGenerated && isGenerated(src) {
		s.SkippedBy = "files.generated"
	}

	return s
}
