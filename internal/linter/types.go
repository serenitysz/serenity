package linter

import (
	"strings"
	"sync"

	"github.com/serenitysz/serenity/internal/rules"
)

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

	NeedsConstAnalysis bool
	// fixFlags has, by rule id, the flag that the config gives to the fixes of a rule. anyFix has
	// the flags that a fix can have, of any rule.
	fixFlags map[uint16]uint8
	anyFix   uint8

	// root and excludes hold the rules' exclude patterns, matched against paths relative to
	// root. byMask caches the rule set for each combination of excluded rules.
	root     string
	excludes []ruleExclude
	byMask   *sync.Map
}

// maskBits is how many rules with exclude patterns a uint64 mask tells apart.
const maskBits = 64

type ruleExclude struct {
	rule     rules.Rule
	patterns []rules.ExcludePattern
}

// add registers rule under one node kind, with the paths it must skip.
func (a *ActiveRules) add(slot *[]rules.Rule, rule rules.Rule, exclude *[]string) {
	*slot = append(*slot, rule)
	a.excludeFor(rule, exclude)
}

// excludeFor records the paths a registered rule must skip.
func (a *ActiveRules) excludeFor(rule rules.Rule, exclude *[]string) {
	if exclude == nil || len(*exclude) == 0 {
		return
	}

	// A mask bit per rule: there are far fewer rules than bits.
	if len(a.excludes) == maskBits {
		panic("linter: more than 64 rules with exclude patterns")
	}

	a.excludes = append(a.excludes, ruleExclude{rule: rule, patterns: rules.CompileExcludes(*exclude)})

	if a.byMask == nil {
		a.byMask = new(sync.Map)
	}
}

// The flags of a fix, as a rule reports it.
const (
	safeFix   = rules.IssueFixableFlag
	unsafeFix = rules.IssueUnsafeFixableFlag
)

// fixFor records that a rule reports fixes with those flags, unless the config sets another.
func (a *ActiveRules) fixFor(id uint16, flags uint8, setting string) {
	if setting != "" {
		flags = rules.FixFlag(setting)
		a.fixFlags[id] = flags
	}

	a.anyFix |= flags
}

// ForFile returns the rules that apply to path: all of them, unless some exclude it.
func (a *ActiveRules) ForFile(path string) *ActiveRules {
	if a == nil || len(a.excludes) == 0 {
		return a
	}

	file := strings.Split(rules.ExcludePath(a.root, path), "/")

	var mask uint64

	for i, ex := range a.excludes {
		for _, pattern := range ex.patterns {
			if pattern.Match(file) {
				mask |= 1 << i
				break
			}
		}
	}

	if mask == 0 {
		return a
	}

	if cached, ok := a.byMask.Load(mask); ok {
		return cached.(*ActiveRules)
	}

	cached, _ := a.byMask.LoadOrStore(mask, a.without(mask))

	return cached.(*ActiveRules)
}

// without returns a copy of a minus the rules whose bit is set in mask.
func (a *ActiveRules) without(mask uint64) *ActiveRules {
	excluded := make(map[rules.Rule]bool, len(a.excludes))
	for i, ex := range a.excludes {
		if mask&(1<<i) != 0 {
			excluded[ex.rule] = true
		}
	}

	keep := func(list []rules.Rule) []rules.Rule {
		out := make([]rules.Rule, 0, len(list))
		for _, rule := range list {
			if !excluded[rule] {
				out = append(out, rule)
			}
		}

		return out
	}

	return &ActiveRules{
		File:       keep(a.File),
		FuncDecl:   keep(a.FuncDecl),
		FuncLit:    keep(a.FuncLit),
		TypeSpec:   keep(a.TypeSpec),
		ValueSpec:  keep(a.ValueSpec),
		Field:      keep(a.Field),
		ImportSpec: keep(a.ImportSpec),
		ReturnStmt: keep(a.ReturnStmt),
		BasicLit:   keep(a.BasicLit),
		CallExpr:   keep(a.CallExpr),
		BlockStmt:  keep(a.BlockStmt),
		BinaryExpr: keep(a.BinaryExpr),
		ForStmt:    keep(a.ForStmt),
		RangeStmt:  keep(a.RangeStmt),
		AssignStmt: keep(a.AssignStmt),
		DeferStmt:  keep(a.DeferStmt),

		NeedsConstAnalysis: a.NeedsConstAnalysis,
	}
}
