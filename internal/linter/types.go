package linter

import (
	"slices"
	"strings"
	"sync/atomic"

	"github.com/serenitysz/serenity/internal/rules"
)

// ActiveRules are the rules that check a file, by the kind of node each one looks at.
type ActiveRules struct {
	File       []rules.Rule
	FuncDecl   []rules.Rule
	FuncLit    []rules.Rule
	TypeSpec   []rules.Rule
	ValueSpec  []rules.Rule
	Field      []rules.Rule
	ImportSpec []rules.Rule
	ReturnStmt []rules.Rule
	BasicLit   []rules.Rule
	CallExpr   []rules.Rule
	BlockStmt  []rules.Rule
	BinaryExpr []rules.Rule
	ForStmt    []rules.Rule
	RangeStmt  []rules.Rule
	AssignStmt []rules.Rule
	DeferStmt  []rules.Rule

	// fixFlags has, by rule id, the flag that the config gives to the fixes of a rule.
	fixFlags map[uint16]uint8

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

// rulesFor returns the rules for the file at path: those of every file, with each override that
// covers it on top, in order.
func (l *Linter) rulesFor(path string) *ActiveRules {
	active := l.ActiveRules
	if len(l.overrides) == 0 {
		return active
	}

	segments := strings.Split(rules.RelPath(l.Config.Root, path), "/")

	for i, over := range l.overrides {
		if slices.ContainsFunc(over.files, func(g rules.Glob) bool { return g.Match(segments) }) {
			active = active.with(i, over.rules)
		}
	}

	return active
}
