package rules

import (
	"go/ast"
	"go/token"
	"iter"
	"slices"
)

// fewIssues is the room of a new list of issues: most files have fewer.
const fewIssues = 32

type Runner struct {
	File *ast.File
	// Src is the text File was parsed from.
	Src []byte
	// Declaring returns the files of the package that may declare a name, at package level or as a
	// method, File among them. Nil stands for a package of its own.
	Declaring       func(name string) iter.Seq[*ast.File]
	Fset            *token.FileSet
	Issues          *[]Issue
	ShouldStop      func() bool
	ConstCandidates map[*ast.Ident]struct{}
	IssuesCount     *uint16
	MaxIssues       int
	Suppressions    *Suppressions
	tokenFile       *token.File
	lines           []int // of tokenFile, set by locate
	line            int   // the index in lines that locate found last
	CurrentFunc     FunctionContext
	Parent          ast.Node
	// Stack holds the nodes from the file down to the node being visited, which is last.
	Stack     []ast.Node
	LoopDepth int
	// ConstDepth is above zero inside a const declaration.
	ConstDepth int
	// Memo lets rules keep per-file facts they compute lazily, so each is computed once.
	Memo map[string]any
	// FixFlags has, by rule id, the flag of every fix of a rule whose fix the config sets.
	FixFlags map[uint16]uint8
}

// TokenFile returns File's entry in Fset. It is looked up once per file, since every lookup
// synchronizes with the other files being parsed into the same set.
func (r *Runner) TokenFile() *token.File {
	if r.tokenFile == nil && r.Fset != nil && r.File != nil {
		r.tokenFile = r.Fset.File(r.File.Package)
	}

	return r.tokenFile
}

// Lines returns how many lines a node takes, or 0 for a file without positions.
func (r *Runner) Lines(node ast.Node) int {
	file := r.TokenFile()
	if file == nil {
		return 0
	}

	return file.PositionFor(node.End(), false).Line - file.PositionFor(node.Pos(), false).Line + 1
}

// FunctionContext is about the function that has the node being visited.
type FunctionContext struct {
	Name            string // "" outside of any
	HasNamedResults bool
	// ReturnsOnlyError is true when the function has exactly one result, of type error.
	ReturnsOnlyError bool
	// Memo lets rules keep per-function facts they compute lazily.
	Memo map[string]any
}

// memoHint is how many facts a file or function usually memoizes.
const memoHint = 2

// Grandparent is the Ancestor depth of a node's grandparent.
const Grandparent = 2

// Remember returns the value memoized under key in memo, computing and storing it on first use.
func Remember[T any](memo *map[string]any, key string, compute func() T) T {
	if v, ok := (*memo)[key].(T); ok {
		return v
	}

	if *memo == nil {
		*memo = make(map[string]any, memoHint)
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
	// Fix has the edits that fix the issue, or nil without a fix.
	Fix *Edit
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

// IsBasicType reports the names of the predeclared types but any and error. Asking the package
// about one of them would search all of it, for a declaration that no code has.
func IsBasicType(name string) bool {
	switch name {
	case "string", "bool", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32",
		"uint64", "uintptr", "byte", "rune", "float32", "float64", "complex64", "complex128":
		return true
	}

	return false
}

// FilesDeclaring returns the files of the package that may declare name: File, whose declaration
// is the one it means, and then the others. Asking for a name can read every file of the package,
// so few issues should need it.
func (r *Runner) FilesDeclaring(name string) iter.Seq[*ast.File] {
	if r.Declaring == nil {
		return slices.Values([]*ast.File{r.File})
	}

	return r.Declaring(name)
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

	// A long list doubles. With a quarter more each time, as append does, it would take five times its size
	// in all. Grow gives what it is asked for only when that is more than double.
	if n := len(*r.Issues); n == cap(*r.Issues) {
		*r.Issues = slices.Grow(*r.Issues, n+fewIssues)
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

// FixFlag returns the flag of the issues of a rule with the fix setting s, 0 for none.
func FixFlag(s string) uint8 {
	switch s {
	case "safe":
		return IssueFixableFlag
	case "unsafe":
		return IssueUnsafeFixableFlag
	default:
		return 0
	}
}

// ReportFixable reports an issue with a fix that keeps what the program does. Without the edits
// it is one without a fix.
func (r *Runner) ReportFixable(pos token.Pos, issue Issue, fix *Edit) bool {
	return r.reportFix(pos, issue, fix, IssueFixableFlag)
}

// ReportUnsafeFixable is ReportFixable for a fix that needs --unsafe.
func (r *Runner) ReportUnsafeFixable(pos token.Pos, issue Issue, fix *Edit) bool {
	return r.reportFix(pos, issue, fix, IssueUnsafeFixableFlag)
}

func (r *Runner) reportFix(pos token.Pos, issue Issue, fix *Edit, flag uint8) bool {
	if set, ok := r.FixFlags[issue.ID]; ok {
		flag = set
	}

	if fix != nil && flag != 0 {
		issue.Fix = fix
		issue.Flags |= flag
	}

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
	// IssueOldFlag marks an issue that was there before the changes that a run is about.
	IssueOldFlag
)

// The ids are in the output, so they never change: a blank one belonged to a rule that is gone.
const (
	// ERRORS

	_ uint16 = iota
	UseErrorStringFormatID
	NoUnwrappedErrorsID

	// IMPORTS

	NoDotImportsID
	NoRestrictedImportsID
	NoRedundantImportAliasID

	// BEST PRACTICES

	NoDeferInLoopID
	UseContextFirstID
	NoBareReturnsID
	NoMagicNumbersID
	UseSliceCapacityID
	MaxParamsID
	NoEmptyStructsID
	UseConstID
	UseGetterReturnID

	// CORRECTNESS

	_
	_
	NoEmptyBlocksID
	NoAmbiguousReturnsID
	NoBoolLiteralCompareID

	// COMPLEXITY

	MaxFuncLinesID
	MaxLineLengthID
	_
	_

	// NAMING

	MaxReceiverNameLengthID
	UseExportedNamePatternID
	UseImportAliasPatternID

	// STYLE

	UseIncDecID

	// SUPPRESSION

	UnusedSuppressionID
	InvalidSuppressionID

	// PARSING

	ParseErrorID
)
