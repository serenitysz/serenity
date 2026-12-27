package rules

import (
	"go/ast"
	"go/token"
	"slices"
)

type Runner struct {
	File *ast.File
	// Src is the text File was parsed from. Fixes change File, never Src.
	Src []byte
	// Package holds the files of File's package, to look declarations up in. Fixes do not
	// change them.
	Package         []*ast.File
	Fset            *token.FileSet
	Cfg             *LinterOptions
	Issues          *[]Issue
	Autofix         bool
	Unsafe          bool
	Modified        bool
	ShouldStop      func() bool
	ConstCandidates map[*ast.Ident]struct{}
	IssuesCount     *uint16
	MaxIssues       int
	Suppressions    *Suppressions
	tokenFile       *token.File
	lines           []int // of tokenFile, set by locate
	line            int   // the index in lines that locate found last
	CurrentFunc     *FunctionContext
	Parent          ast.Node
	// Stack holds the nodes from the file down to the node being visited, which is last.
	Stack     []ast.Node
	LoopDepth int
	// ConstDepth is above zero inside a const declaration.
	ConstDepth int
	// Memo lets rules keep per-file facts they compute lazily, so each is computed once.
	Memo map[string]bool
	// afterWalk holds AST edits that must wait until the walk over File ends, such as
	// inserting a declaration: shifting File.Decls mid-walk skips or repeats declarations.
	afterWalk []func()
}

// TokenFile returns File's entry in Fset. It is looked up once per file, since every lookup
// synchronizes with the other files being parsed into the same set.
func (r *Runner) TokenFile() *token.File {
	if r.tokenFile == nil && r.Fset != nil && r.File != nil {
		r.tokenFile = r.Fset.File(r.File.Package)
	}

	return r.tokenFile
}

// AfterWalk schedules fn to run once the AST walk over the current file has finished.
func (r *Runner) AfterWalk(fn func()) {
	r.afterWalk = append(r.afterWalk, fn)
}

// FinishWalk runs the edits scheduled with AfterWalk, in order.
func (r *Runner) FinishWalk() {
	for _, fn := range r.afterWalk {
		fn()
	}

	r.afterWalk = nil
}

type FunctionContext struct {
	Name            string
	HasNamedResults bool
	// ReturnsOnlyError is true when the function has exactly one result, of type error.
	ReturnsOnlyError bool
	// Memo lets rules keep per-function facts they compute lazily.
	Memo map[string]bool
}

// memoHint is how many facts a file or function usually memoizes.
const memoHint = 2

// Grandparent is the Ancestor depth of a node's grandparent.
const Grandparent = 2

// Remember returns the value memoized under key in memo, computing and storing it on first use.
func Remember(memo *map[string]bool, key string, compute func() bool) bool {
	if v, ok := (*memo)[key]; ok {
		return v
	}

	if *memo == nil {
		*memo = make(map[string]bool, memoHint)
	}

	v := compute()
	(*memo)[key] = v

	return v
}

type Issue struct {
	ArgStr1 string
	Path    string
	ArgInt1 uint32
	ArgInt2 uint32
	Line    uint32
	Column  uint32
	// EndColumn is the byte column after the last one the issue covers, or 0 when the rule
	// does not know where the problem ends.
	EndColumn uint32
	ID        uint16
	Flags     uint8
	Severity  Severity
}

// Stopped reports whether a rule should report nothing more: the run was told to stop, or
// the issue limit is reached.
func (r *Runner) Stopped() bool {
	// A run without an issue limit never stops early. Testing that first keeps Stopped
	// small enough to inline into every rule.
	if r.ShouldStop == nil && r.MaxIssues <= 0 {
		return false
	}

	return r.stoppedAtLimit()
}

func (r *Runner) stoppedAtLimit() bool {
	return (r.ShouldStop != nil && r.ShouldStop()) || r.ReachedMax()
}

func (r *Runner) ReachedMax() bool {
	return r.MaxIssues > 0 && r.IssuesCount != nil && int(*r.IssuesCount) >= r.MaxIssues
}

func (r *Runner) ShouldAutofix() bool {
	return r != nil && r.Autofix
}

func (r *Runner) ShouldAutofixUnsafe() bool {
	return r != nil && r.Autofix && r.Unsafe
}

// CanFix reports whether a safe fix may rewrite the issue id reported at pos: fixes are on
// and no suppression comment covers it. A suppressed issue must stay as written.
func (r *Runner) CanFix(id uint16, pos token.Pos) bool {
	return r.ShouldAutofix() && !r.Suppressed(id, pos)
}

// CanFixUnsafe is CanFix for fixes that need --unsafe.
func (r *Runner) CanFixUnsafe(id uint16, pos token.Pos) bool {
	return r.ShouldAutofixUnsafe() && !r.Suppressed(id, pos)
}

// Suppressed reports whether a suppression comment covers the issue id reported at pos.
func (r *Runner) Suppressed(id uint16, pos token.Pos) bool {
	if r == nil || r.Suppressions == nil {
		return false
	}

	_, line, _ := r.locate(pos)

	return r.Suppressions.Covers(id, line)
}

// Ancestor returns the node n levels above the visited node: 1 is its parent.
func (r *Runner) Ancestor(n int) ast.Node {
	if i := len(r.Stack) - 1 - n; i >= 0 && i < len(r.Stack) {
		return r.Stack[i]
	}

	return nil
}

func (r *Runner) Report(pos token.Pos, issue Issue) bool {
	if r.ReachedMax() {
		return false
	}

	if r.IssuesCount != nil {
		*r.IssuesCount++
	}

	if path, line, column := r.locate(pos); line > 0 {
		issue.Path, issue.Line, issue.Column = path, uint32(line), uint32(column)
	}

	*r.Issues = append(*r.Issues, issue)

	return true
}

// locate returns the path, line and column of pos, or a zero line when it has none. The line is
// the file's own, whatever a //line comment says.
//
// All the rules report in the same file, often on the line of the last issue, so this keeps both
// instead of asking the FileSet, which takes two locks and two searches.
func (r *Runner) locate(pos token.Pos) (path string, line, column int) {
	if r.Fset == nil || !pos.IsValid() {
		return "", 0, 0
	}

	file := r.TokenFile()
	if file == nil || int(pos) < file.Base() || int(pos) > file.Base()+file.Size() {
		p := r.Fset.PositionFor(pos, false)
		return p.Filename, p.Line, p.Column
	}

	if r.lines == nil {
		r.lines = file.Lines()
	}

	offset := int(pos) - file.Base()

	if i := r.line; offset < r.lines[i] || i+1 < len(r.lines) && offset >= r.lines[i+1] {
		i, found := slices.BinarySearch(r.lines, offset)
		if !found {
			i--
		}

		r.line = i
	}

	return file.Name(), r.line + 1, offset - r.lines[r.line] + 1
}

func (r *Runner) ReportFixable(pos token.Pos, issue Issue) bool {
	issue.Flags |= IssueFixableFlag
	return r.Report(pos, issue)
}

func (r *Runner) ReportUnsafeFixable(pos token.Pos, issue Issue) bool {
	issue.Flags |= IssueUnsafeFixableFlag
	return r.Report(pos, issue)
}

func (r *Runner) ReportFixed(pos token.Pos, issue Issue) bool {
	issue.Flags |= IssueFixableFlag | IssueFixedFlags
	return r.Report(pos, issue)
}

func (r *Runner) ReportFixedUnsafe(pos token.Pos, issue Issue) bool {
	issue.Flags |= IssueUnsafeFixableFlag | IssueFixedFlags
	return r.Report(pos, issue)
}

func (i Issue) Filename() string {
	return i.Path
}

func (i Issue) LineNumber() int {
	return int(i.Line)
}

func (i Issue) ColumnNumber() int {
	return int(i.Column)
}

func (i Issue) IsFixable() bool {
	return i.Flags&(IssueFixableFlag|IssueUnsafeFixableFlag) != 0
}

func (i Issue) RequiresUnsafeFix() bool {
	return i.Flags&IssueUnsafeFixableFlag != 0
}

func (i Issue) WasFixed() bool {
	return i.Flags&IssueFixedFlags != 0
}

// Issue flags

const (
	IssueExperimentalFlag uint8 = 1 << iota
	IssueFixedFlags
	IssueFixableFlag
	IssueUnsafeFixableFlag
)

// The ids are in the output, so they never change: a blank one belonged to a rule that is gone.
const (
	// ERRORS

	_ uint16 = iota
	ErrorStringFormatID
	ErrorNotWrappedID

	// IMPORTS

	NoDotImportsID
	DisallowedPackagesID
	RedundantImportAliasID

	// BEST PRACTICES

	NoDeferInLoopID
	UseContextInFirstParamID
	NoBareReturnsID
	NoMagicNumbersID
	UseSliceCapacityID
	MaxParamsID
	AvoidEmptyStructsID
	AlwaysPreferConstID
	GetMustReturnValueID

	// CORRECTNESS

	_
	_
	EmptyBlockID
	AmbiguousReturnID
	BoolLiteralExpressionsID

	// COMPLEXITY

	MaxFuncLinesID
	MaxLineLengthID
	_
	_

	// NAMING

	ReceiverNameID
	ExportedIdentifiersID
	ImportedIdentifiersID

	// STYLE

	PreferIncDecID

	// SUPPRESSION

	UnusedSuppressionID
	InvalidSuppressionID

	// PARSING

	ParseErrorID
)
