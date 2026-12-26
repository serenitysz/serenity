package linter

import (
	"go/ast"
	"go/token"
	"os"
	"strings"
	"sync"

	"github.com/serenitysz/serenity/internal/rules"
)

const (
	finalFileIssueCap = 32
	defaultFileMode   = os.FileMode(0o644)
)

type PackageJob struct {
	dirPath string
	files   []string
}

type cachedBatch struct {
	data       []byte
	issueCount int
	issueStart int
	inputs     []packageInput
}

type issueBatch struct {
	issues []rules.Issue
	cached *cachedBatch
}

func (b issueBatch) count() int {
	if b.cached != nil {
		return b.cached.issueCount
	}

	return len(b.issues)
}

// parsedPackage holds the files of a package that parsed. pkgFiles, pkgPaths and pkgSrcs
// are parallel.
type parsedPackage struct {
	pkgFiles     []*ast.File
	pkgPaths     []string
	pkgSrcs      [][]byte
	fset         *token.FileSet
	suppressions map[string][]rules.Suppression
	// generated holds the sources of the package's generated files, which are not parsed.
	generated [][]byte
}

func newParsedPackage(fset *token.FileSet, files int) parsedPackage {
	return parsedPackage{
		pkgFiles:     make([]*ast.File, 0, files),
		pkgPaths:     make([]string, 0, files),
		pkgSrcs:      make([][]byte, 0, files),
		fset:         fset,
		suppressions: make(map[string][]rules.Suppression, files),
	}
}

func (p *parsedPackage) add(path string, src []byte, file *ast.File, suppressions []rules.Suppression) {
	p.pkgFiles = append(p.pkgFiles, file)
	p.pkgPaths = append(p.pkgPaths, path)
	p.pkgSrcs = append(p.pkgSrcs, src)
	p.suppressions[path] = suppressions
}

type AnalysisParams struct {
	parsedPackage
	autofix bool
	rules   *ActiveRules
	// first takes each file's issues in a run with an issue limit, and skips the files past
	// it. Nil without a limit.
	first *firstIssues
}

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

	NeedsConstAnalysis    bool
	HasAutofixRules       bool
	HasUnsafeAutofixRules bool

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

	patterns := make([]rules.ExcludePattern, len(*exclude))
	for i, pattern := range *exclude {
		patterns[i] = rules.CompileExclude(pattern)
	}

	a.excludes = append(a.excludes, ruleExclude{rule: rule, patterns: patterns})

	if a.byMask == nil {
		a.byMask = new(sync.Map)
	}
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

		NeedsConstAnalysis:    a.NeedsConstAnalysis,
		HasAutofixRules:       a.HasAutofixRules,
		HasUnsafeAutofixRules: a.HasUnsafeAutofixRules,
	}
}

func (a *ActiveRules) Run(runner *rules.Runner, node ast.Node) {
	switch n := node.(type) {
	case *ast.File:
		runRules(a.File, runner, n)
	case *ast.FuncDecl:
		runRules(a.FuncDecl, runner, n)
	case *ast.FuncLit:
		runRules(a.FuncLit, runner, n)
	case *ast.TypeSpec:
		runRules(a.TypeSpec, runner, n)
	case *ast.ValueSpec:
		runRules(a.ValueSpec, runner, n)
	case *ast.Field:
		runRules(a.Field, runner, n)
	case *ast.ImportSpec:
		runRules(a.ImportSpec, runner, n)
	case *ast.ReturnStmt:
		runRules(a.ReturnStmt, runner, n)
	case *ast.BasicLit:
		runRules(a.BasicLit, runner, n)
	case *ast.CallExpr:
		runRules(a.CallExpr, runner, n)
	case *ast.BlockStmt:
		runRules(a.BlockStmt, runner, n)
	case *ast.BinaryExpr:
		runRules(a.BinaryExpr, runner, n)
	case *ast.ForStmt:
		runRules(a.ForStmt, runner, n)
	case *ast.RangeStmt:
		runRules(a.RangeStmt, runner, n)
	case *ast.AssignStmt:
		runRules(a.AssignStmt, runner, n)
	case *ast.DeferStmt:
		runRules(a.DeferStmt, runner, n)
	}
}

func runRules(active []rules.Rule, runner *rules.Runner, node ast.Node) {
	for _, rule := range active {
		rule.Run(runner, node)
	}
}
