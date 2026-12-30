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
	Declaring func(name string) iter.Seq[*ast.File]
	// Locks reports whether another file of the package may declare a type with something of the packages
	// sync and sync/atomic in it. Nil stands for a package of its own.
	Locks func(name string) bool
	// Defers reports whether the package may defer a function or a method with a name, or give it to
	// something that does. Nil stands for a file that nobody else sees.
	Defers func(name string) bool
	// Headers has those of the files in the folder, File among them, whatever their package. The ones of the
	// run come first, in the order in which readers look for what a package says of itself: doc.go, then
	// the file with its name, and then the others. Nil stands for a file without a folder.
	Headers iter.Seq[Header]
	// Twins returns the names of functions and methods that the package seems to have twice, but for capital
	// letters: naming.Twins says which count. Nil stands for a package without any.
	Twins func() []string
	// InRoot reports whether the folder of the file has the go.mod of its module: people give that one the
	// name that they want. Nil stands for a file without a folder.
	InRoot func() bool
	// GoMinor returns the minor version of Go 1 that the code is for. Nil stands for the newest one.
	GoMinor         func() int
	Fset            *token.FileSet
	Issues          *[]Issue
	ConstCandidates map[*ast.Ident]struct{}
	Suppressions    *Suppressions
	rule            *Rule // the one that is running
	tokenFile       *token.File
	imported        []string // the names of the imports, set by Imported
	lines           []int    // of tokenFile, set by locate
	line            int      // the index in lines that locate found last
	CurrentFunc     FunctionContext
	Parent          ast.Node
	// Stack holds the nodes from the file down to the node being visited, which is last.
	Stack     []ast.Node
	LoopDepth int
	// ConstDepth is above zero inside a const declaration.
	ConstDepth int
	// Memo lets rules keep per-file facts they compute lazily, so each is computed once.
	Memo map[string]any
	// Size is what the rules about the size of a function have counted so far in the declaration that has the
	// node being visited.
	Size Size
	// FileLines are those of the file, once a rule has counted them.
	FileLines LineCount
	// Texts are the strings that a rule has seen so far in the file.
	Texts []Text
}

// Size is how much there is in a function declaration, with the function literals in it. The rules with a
// limit for one of these count while the walk goes on, so that none of them walks the function again.
type Size struct {
	Statements, Paths, Cognitive int
	CallsItself                  bool
}

// LineCount has how many lines have code, how many of these also have a comment, how many only have comments, and how
// many are blank, also those in a string. The blank ones in a comment are none of these.
type LineCount struct{ Code, Both, Comments, Blank int }

// Text is a string literal, and the closest call that it is an argument of, or nil.
type Text struct {
	Lit  *ast.BasicLit
	Call *ast.CallExpr
}

// Header is a file up to its package clause.
type Header struct {
	*ast.File
	Path string
	// Checked is set when the run is about the file.
	Checked bool
}

// Check looks at a node, the last of the runner's Stack, and reports what a rule finds in it.
type Check func(r *Runner, node ast.Node)

// Rule is a rule as the config sets it. Its issues get the id and the severity from here.
type Rule struct {
	Check    Check
	Fix      string // what the config says of its fixes, or "" for what each one is
	ID       uint16
	Severity Severity
}

// Run runs rules on a node.
func (r *Runner) Run(active []Rule, node ast.Node) {
	for i := range active {
		r.rule = &active[i]
		r.rule.Check(r, node)
	}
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
	if r.TokenFile() == nil {
		return 0
	}

	last := r.Line(node.End()) // first, as an issue is often where the node starts, and locate keeps the last line

	return int(last-r.Line(node.Pos())) + 1
}

// Line returns the line of a position, or 0 for a file without positions.
func (r *Runner) Line(pos token.Pos) uint32 {
	_, line, _ := r.locate(pos)
	return uint32(line)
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
	// A package does not declare what one of its files imports.
	if r.Declaring == nil || r.Imported(name) != nil {
		return slices.Values([]*ast.File{r.File})
	}

	return r.Declaring(name)
}

// Imported returns the first import that the file has under a name, or nil.
func (r *Runner) Imported(name string) *ast.ImportSpec {
	if r.imported == nil {
		r.imported = make([]string, len(r.File.Imports))

		for i, spec := range r.File.Imports {
			r.imported[i] = ImportName(spec)
		}
	}

	if i := slices.Index(r.imported, name); i >= 0 {
		return r.File.Imports[i]
	}

	return nil
}

// Suppressed reports whether a suppression comment covers an issue of the running rule at pos.
func (r *Runner) Suppressed(pos token.Pos) bool {
	if r.Suppressions == nil {
		return false
	}

	_, line, _ := r.locate(pos)

	return r.Suppressions.Covers(r.rule.ID, line)
}

// Ancestor returns the node n levels above the visited node: 1 is its parent.
func (r *Runner) Ancestor(n int) ast.Node {
	if i := len(r.Stack) - 1 - n; i >= 0 && i < len(r.Stack) {
		return r.Stack[i]
	}

	return nil
}

// Report reports an issue of the running rule at pos.
func (r *Runner) Report(pos token.Pos, issue Issue) {
	issue.ID, issue.Severity = r.rule.ID, r.rule.Severity

	if path, line, column := r.locate(pos); line > 0 {
		issue.Path, issue.Line, issue.Column = path, uint32(line), uint32(column)
	}

	// A long list doubles. With a quarter more each time, as append does, it would take five times its size
	// in all. Grow gives what it is asked for only when that is more than double.
	if n := len(*r.Issues); n == cap(*r.Issues) {
		*r.Issues = slices.Grow(*r.Issues, n+fewIssues)
	}

	*r.Issues = append(*r.Issues, issue)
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
		r.line = lineNear(i, r.lines, offset)
	}

	return file.Name(), r.line + 1, offset - r.lines[r.line] + 1
}

// lineNear returns the index of the line that has an offset. It looks further and further away from another line,
// which most of the time is close.
func lineNear(line int, starts []int, offset int) int {
	const wider = 2

	from, to := line, line+1

	for step := 1; offset < starts[from]; step *= wider {
		from, to = max(from-step, 0), from
	}

	for step := 1; to < len(starts) && offset >= starts[to]; step *= wider {
		from, to = to, min(to+step, len(starts))
	}

	i, found := slices.BinarySearch(starts[from:to], offset)
	if !found {
		i--
	}

	return from + i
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
func (r *Runner) ReportFixable(pos token.Pos, issue Issue, fix *Edit) {
	r.reportFix(pos, issue, fix, IssueFixableFlag)
}

// ReportUnsafeFixable is ReportFixable for a fix that needs --unsafe.
func (r *Runner) ReportUnsafeFixable(pos token.Pos, issue Issue, fix *Edit) {
	r.reportFix(pos, issue, fix, IssueUnsafeFixableFlag)
}

func (r *Runner) reportFix(pos token.Pos, issue Issue, fix *Edit, flag uint8) {
	if r.rule.Fix != "" {
		flag = FixFlag(r.rule.Fix)
	}

	if fix != nil && flag != 0 {
		issue.Fix = fix
		issue.Flags |= flag
	}

	r.Report(pos, issue)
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

	// Those that Revive has on by default.

	UseErrorLastID
	UseErrorfID
	NoBlankImportsID
	NoUnexportedReturnsID
	NoUnusedParamsID
	NoBasicContextKeysID
	NoUnreachableCodeID
	NoBuiltinShadowingID
	NoDurationUnitSuffixID
	NoGenericReceiverNamesID
	NoRepeatedPackageNameID
	UseConsistentReceiverNamesID
	UseErrorNamingID
	UseGoNamingID
	UseInitialismsID
	UseDocCommentFormatID
	UseExportedCommentsID
	UsePackageCommentsID
	NoBlankRangeValueID
	NoRedundantVarDeclarationsID
	NoSuperfluousElseID

	// Those that find bugs.

	NoAtomicAssignID
	NoCapturedResultsID
	NoSyncByValueID
	NoWaitgroupGoMisuseID
	NoExitAfterDeferID
	NoIdenticalBranchesID
	NoIdenticalConditionsID
	NoIdenticalOperandsID
	NoInvalidDatesID
	NoInvalidStructTagsID
	NoRecoverOutsideDeferID
	NoReturnInDeferID
	NoUnconditionalRecursionID
	NoValueReceiverChangesID
	NoWrongMarshalReceiverID
	NoDeepExitID
	NoDeferredCallChainsID
	NoExplicitGCID
	NoInsecureURLsID
	NoUncheckedTypeAssertionsID
	UseDecimalDatesID

	// Those that limit how much code there is in one place.

	MaxCognitiveComplexityID
	MaxCyclomaticComplexityID
	MaxFuncStatementsID
	MaxNestingID
	MaxResultsID
	MaxFileLinesID
	MaxExportedStructsID
	MinCommentDensityID
	NoRepeatedStringsID

	// Those that make the flow of a function simpler.

	NoRedundantBoolIfID
	NoRedundantIfReturnID
	NoSingleCaseSwitchID
	NoUselessBreakID
	NoUselessFallthroughID
	NoUselessReturnID
	UseCheapOperandFirstID
	UseDefaultLastID
	UseEarlyReturnID
	UseSwitchDefaultID

	// Those for code that a newer Go, or none at all, can replace.

	UseAnyID
	UseErrorsNewID
	UseFmtPrintID
	UseNewID
	UseSlicesConcatID
	UseSlicesSortID
	UseWaitgroupGoID
	NoRedundantBuildTagsID
	NoRedundantFormatID
	NoRedundantTestMainExitID

	// Those about names of packages, files, imports and locals, and about how a comment is written.

	NoConfusingNamesID
	NoImportShadowingID
	NoStdPackageNamesID
	NoVaguePackageNamesID
	UseEpochUnitSuffixID
	UseFileNamePatternID
	UseLowercaseLocalsID
	UseMatchingPackageNameID
	UsePackageNameFormatID
	UseCommentSpacingID
	UseFileHeaderID

	// Those about style.

	NoUnusedReceiversID
	NoFlagParamsID
	NoParamReassignID
	NoNestedStructsID
	NoMultilineIfInitID
	NoPaddedBlocksID
	NoDuplicateImportsID
	UseMapStyleID
	UseSliceStyleID
	UseParamTypeStyleID
	UseResultTypeStyleID
	NoRestrictedCharactersID
	UseStringPatternsID

	// The other one about suppressions.

	ExpiredSuppressionID

	ruleIDLimit
)
