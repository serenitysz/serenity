package rules

import (
	"go/ast"
	"go/token"
)

type Runner struct {
	File            *ast.File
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
	Suppressions    []Suppression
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

// Remember returns the value memoized under key in memo, computing and storing it on first use.
func Remember(memo *map[string]bool, key string, compute func() bool) bool {
	if v, ok := (*memo)[key]; ok {
		return v
	}

	if *memo == nil {
		*memo = make(map[string]bool, 2)
	}

	v := compute()
	(*memo)[key] = v

	return v
}

type LinterOptions struct {
	Linter      LinterRules         `json:"linter" yaml:"linter" toml:"linter"`
	File        *GoFileOptions      `json:"go,omitempty" yaml:"go,omitempty" toml:"go,omitempty"`
	Git         *GitOptions         `json:"git,omitempty" yaml:"git,omitempty" toml:"git,omitempty"`
	Schema      string              `json:"$schema" yaml:"$schema,omitempty" toml:"$schema,omitempty"`
	Extends     *[]string           `json:"extends,omitempty" yaml:"extends,omitempty" toml:"extends,omitempty"`
	Assistance  *AssistanceOptions  `json:"assistance,omitempty" yaml:"assistance,omitempty" toml:"assistance,omitempty"`
	Performance *PerformanceOptions `json:"performance,omitempty" yaml:"performance,omitempty" toml:"performance,omitempty"`
}

func (l *LinterOptions) GetMaxIssues() uint16 {
	if l.Linter.Issues != nil {
		return l.Linter.Issues.Max
	}

	return 0
}

func (l *LinterOptions) ShouldAutofix() bool {
	return l.Assistance != nil &&
		l.Assistance.Use &&
		l.Assistance.AutoFix != nil && *l.Assistance.AutoFix
}

type Issue struct {
	ArgStr1  string
	Path     string
	ArgInt1  uint32
	ArgInt2  uint32
	Line     uint32
	Column   uint32
	ID       uint16
	Flags    uint8
	Severity Severity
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
	if r == nil || len(r.Suppressions) == 0 {
		return false
	}

	line := 0
	if r.Fset != nil && pos.IsValid() {
		if file := r.Fset.File(pos); file != nil {
			line = file.Line(pos)
		}
	}

	for i := range r.Suppressions {
		if r.Suppressions[i].Covers(id, line) {
			return true
		}
	}

	return false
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

	if r.Fset != nil && pos.IsValid() {
		file := r.Fset.File(pos)
		if file != nil {
			p := file.Position(pos)
			issue.Path = file.Name()
			issue.Line = uint32(p.Line)
			issue.Column = uint32(p.Column)
		}
	}

	*r.Issues = append(*r.Issues, issue)

	return true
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

type GitOptions struct {
	Use         bool    `json:"use" yaml:"use" toml:"use"`
	Ignore      *bool   `json:"ignore,omitempty" yaml:"ignore,omitempty" toml:"ignore,omitempty"`
	ChangedOnly *bool   `json:"changedOnly,omitempty" yaml:"changedOnly,omitempty" toml:"changedOnly,omitempty"`
	StagedOnly  *bool   `json:"stagedOnly,omitempty" yaml:"stagedOnly,omitempty" toml:"stagedOnly,omitempty"`
	Branch      *string `json:"branch,omitempty" yaml:"branch,omitempty" toml:"branch,omitempty"`
	Root        *string `json:"root,omitempty" yaml:"root,omitempty" toml:"root,omitempty"`
}

type GoFileOptions struct {
	Exclude     *[]string `json:"exclude,omitempty" yaml:"exclude,omitempty" toml:"exclude,omitempty"`
	MaxFileSize *int64    `json:"maxFileSize,omitempty" yaml:"maxFileSize,omitempty" toml:"maxFileSize,omitempty"`
}

type PerformanceOptions struct {
	Use     bool  `json:"use,omitempty" yaml:"use,omitempty" toml:"use,omitempty"`
	Threads *int  `json:"threads,omitempty" yaml:"threads,omitempty" toml:"threads,omitempty"`
	Caching *bool `json:"caching,omitempty" yaml:"caching,omitempty" toml:"caching,omitempty"`
}

type AssistanceOptions struct {
	Use     bool  `json:"use,omitempty" yaml:"use,omitempty" toml:"use,omitempty"`
	AutoFix *bool `json:"autofix,omitempty" yaml:"autofix,omitempty" toml:"autofix,omitempty"`
}

type LinterRules struct {
	Use    bool                 `json:"use" yaml:"use" toml:"use"`
	Rules  LinterRulesGroup     `json:"rules"  yaml:"rules" toml:"rules"`
	Issues *LinterIssuesOptions `json:"issues,omitempty" yaml:"issues,omitempty" toml:"issues,omitempty"`
	// FailOn is the lowest severity that makes `serenity check` exit with 1: error, warn, info or never.
	FailOn string `json:"failOn,omitempty" yaml:"failOn,omitempty" toml:"failOn,omitempty"`
}

type LinterIssuesOptions struct {
	Use bool   `json:"use" yaml:"use" toml:"use"`
	Max uint16 `json:"max" yaml:"max" toml:"max"`
}

type LinterBaseRule struct {
	Severity string `json:"severity" yaml:"severity" toml:"severity"`
}

type AnyMaxValueBasedRule struct {
	Severity string  `json:"severity" yaml:"severity" toml:"severity"`
	Max      *uint16 `json:"max,omitempty" yaml:"max,omitempty" toml:"max,omitempty"`
}

type AnyPatternBasedRule struct {
	Severity string  `json:"severity" yaml:"severity" toml:"severity"`
	Pattern  *string `json:"pattern,omitempty" yaml:"pattern,omitempty" toml:"pattern,omitempty"`
}

type LinterRulesGroup struct {
	UseRecommended *bool                    `json:"recommended,omitempty" yaml:"recommended,omitempty" toml:"recommended,omitempty"`
	Errors         *ErrorHandlingRulesGroup `json:"errors,omitempty" yaml:"errors,omitempty" toml:"errors,omitempty"`
	Imports        *ImportRulesGroup        `json:"imports,omitempty" yaml:"imports,omitempty" toml:"imports,omitempty"`
	BestPractices  *BestPracticesRulesGroup `json:"bestPractices,omitempty" yaml:"bestPractices,omitempty" toml:"bestPractices,omitempty"`
	Correctness    *CorrectnessRulesGroup   `json:"correctness,omitempty" yaml:"correctness,omitempty" toml:"correctness,omitempty"`
	Complexity     *ComplexityRulesGroup    `json:"complexity,omitempty" yaml:"complexity,omitempty" toml:"complexity,omitempty"`
	Naming         *NamingRulesGroup        `json:"naming,omitempty" yaml:"naming,omitempty" toml:"naming,omitempty"`
	Style          *StyleRulesGroup         `json:"style,omitempty" yaml:"style,omitempty" toml:"style,omitempty"`
}

type ErrorHandlingRulesGroup struct {
	Use               bool            `json:"use" yaml:"use" toml:"use"`
	NoErrorShadowing  *LinterBaseRule `json:"noErrorShadowing,omitempty" yaml:"noErrorShadowing,omitempty" toml:"noErrorShadowing,omitempty"`
	ErrorStringFormat *LinterBaseRule `json:"errorStringFormat,omitempty" yaml:"errorStringFormat,omitempty" toml:"errorStringFormat,omitempty"`
	ErrorNotWrapped   *LinterBaseRule `json:"errorNotWrapped,omitempty" yaml:"errorNotWrapped,omitempty" toml:"errorNotWrapped,omitempty"`
}

type ImportRulesGroup struct {
	Use                  bool                    `json:"use" yaml:"use" toml:"use"`
	NoDotImports         *LinterBaseRule         `json:"noDotImports,omitempty" yaml:"noDotImports,omitempty" toml:"noDotImports,omitempty"`
	DisallowedPackages   *DisallowedPackagesRule `json:"disallowedPackages,omitempty" yaml:"disallowedPackages,omitempty" toml:"disallowedPackages,omitempty"`
	RedundantImportAlias *LinterBaseRule         `json:"redundantImportAlias,omitempty" yaml:"redundantImportAlias,omitempty" toml:"redundantImportAlias,omitempty"`
}

type BestPracticesRulesGroup struct {
	Use                    bool                  `json:"use" yaml:"use" toml:"use"`
	SimplifyBooleanReturn  *LinterBaseRule       `json:"simplifyBooleanReturn,omitempty" yaml:"simplifyBooleanReturn,omitempty" toml:"simplifyBooleanReturn,omitempty"`
	GetMustReturnValue     *LinterBaseRule       `json:"getMustReturnValue,omitempty" yaml:"getMustReturnValue,omitempty" toml:"getMustReturnValue,omitempty"`
	PreferEarlyReturn      *LinterBaseRule       `json:"preferEarlyReturn,omitempty" yaml:"preferEarlyReturn,omitempty" toml:"preferEarlyReturn,omitempty"`
	RedundantErrorCheck    *LinterBaseRule       `json:"redundantErrorCheck,omitempty" yaml:"redundantErrorCheck,omitempty" toml:"redundantErrorCheck,omitempty"`
	NoDeferInLoop          *LinterBaseRule       `json:"noDeferInLoop,omitempty" yaml:"noDeferInLoop,omitempty" toml:"noDeferInLoop,omitempty"`
	UseContextInFirstParam *LinterBaseRule       `json:"useContextInFirstParam,omitempty" yaml:"useContextInFirstParam,omitempty" toml:"useContextInFirstParam,omitempty"`
	NoBareReturns          *LinterBaseRule       `json:"noBareReturns,omitempty" yaml:"noBareReturns,omitempty" toml:"noBareReturns,omitempty"`
	NoMagicNumbers         *LinterBaseRule       `json:"noMagicNumbers,omitempty" yaml:"noMagicNumbers,omitempty" toml:"noMagicNumbers,omitempty"`
	UseSliceCapacity       *LinterBaseRule       `json:"useSliceCapacity,omitempty" yaml:"useSliceCapacity,omitempty" toml:"useSliceCapacity,omitempty"`
	MaxParams              *AnyMaxValueBasedRule `json:"maxParams,omitempty" yaml:"maxParams,omitempty" toml:"maxParams,omitempty"`
	AvoidEmptyStructs      *LinterBaseRule       `json:"avoidEmptyStructs,omitempty" yaml:"avoidEmptyStructs,omitempty" toml:"avoidEmptyStructs,omitempty"`
	AlwaysPreferConst      *LinterBaseRule       `json:"alwaysPreferConst,omitempty" yaml:"alwaysPreferConst,omitempty" toml:"alwaysPreferConst,omitempty"`
}

type CorrectnessRulesGroup struct {
	Use                    bool                  `json:"use" yaml:"use" toml:"use"`
	UnusedReceiver         *LinterBaseRule       `json:"unusedReceiver,omitempty" yaml:"unusedReceiver,omitempty" toml:"unusedReceiver,omitempty"`
	UnusedParams           *LinterBaseRule       `json:"ununsedParams,omitempty" yaml:"unusedParams,omitempty" toml:"unusedParams,omitempty"`
	EmptyBlock             *LinterBaseRule       `json:"emptyBlock,omitempty" yaml:"emptyBlock,omitempty" toml:"emptyBlock,omitempty"`
	BoolLiteralExpressions *LinterBaseRule       `json:"boolLiteralExpressions,omitempty" yaml:"boolLiteralExpressions,omitempty" toml:"boolLiteralExpressions,omitempty"`
	AmbiguousReturns       *AmbiguousReturnsRule `json:"ambiguousReturns,omitempty" yaml:"ambiguousReturns,omitempty" toml:"ambiguousReturns,omitempty"`
}

type ComplexityRulesGroup struct {
	Use                  bool                  `json:"use" yaml:"use" toml:"use"`
	MaxFuncLines         *AnyMaxValueBasedRule `json:"maxFuncLines,omitempty" yaml:"maxFuncLines,omitempty" toml:"maxFuncLines,omitempty"`
	MaxLineLength        *AnyMaxValueBasedRule `json:"maxLineLength,omitempty" yaml:"maxLineLength,omitempty" toml:"maxLineLength,omitempty"`
	MaxNestingDepth      *AnyMaxValueBasedRule `json:"maxNestingDepth,omitempty" yaml:"maxNestingDepth,omitempty" toml:"maxNestingDepth,omitempty"`
	CyclomaticComplexity *AnyMaxValueBasedRule `json:"cyclomaticComplexity,omitempty" yaml:"cyclomaticComplexity,omitempty" toml:"cyclomaticComplexity,omitempty"`
}

type NamingRulesGroup struct {
	Use                 bool                 `json:"use" yaml:"use" toml:"use"`
	ReceiverNames       *ReceiverNamesRule   `json:"receiverNames,omitempty" yaml:"receiverNames,omitempty" toml:"receiverNames,omitempty"`
	ExportedIdentifiers *AnyPatternBasedRule `json:"exportedIdentifiers,omitempty" yaml:"exportedIdentifiers,omitempty" toml:"exportedIdentifiers,omitempty"`
	ImportedIdentifiers *AnyPatternBasedRule `json:"importedIdentifiers,omitempty" yaml:"importedIdentifiers,omitempty" toml:"importedIdentifiers,omitempty"`
	BannedChars         *BannedCharsRule     `json:"bannedChars,omitempty" yaml:"bannedChars,omitempty" toml:"bannedChars,omitempty"`
}

type StyleRulesGroup struct {
	Use             bool                  `json:"use" yaml:"use" toml:"use"`
	PreferIncDec    *LinterBaseRule       `json:"preferIncDec,omitempty" yaml:"preferIncDec,omitempty" toml:"preferIncDec,omitempty"`
	MaxLineLength   *AnyMaxValueBasedRule `json:"maxLineLength,omitempty" yaml:"maxLineLength,omitempty" toml:"maxLineLength,omitempty"`
	PackageComments *PackageCommentsRule  `json:"packageComments,omitempty" yaml:"packageComments,omitempty" toml:"packageComments,omitempty"`
	CommentSpacing  *CommentSpacingRule   `json:"commentSpacing,omitempty" yaml:"commentSpacing,omitempty" toml:"commentSpacing,omitempty"`
	FileHeader      *FileHeaderRule       `json:"fileHeader,omitempty" yaml:"fileHeader,omitempty" toml:"fileHeader,omitempty"`
}

// SINGLE RULES STRUCTS

type FileHeaderRule struct {
	Severity     string `json:"severity" yaml:"severity" toml:"severity"`
	Header       string `json:"header" yaml:"header" toml:"header"`
	AllowShebang *bool  `json:"allowShebang,omitempty" yaml:"allowShebang,omitempty" toml:"allowShebang,omitempty"`
}

type CommentSpacingRule struct {
	Severity   string    `json:"severity" yaml:"severity" toml:"severity"`
	Exceptions *[]string `json:"exceptions,omitempty" yaml:"exceptions,omitempty" toml:"exceptions,omitempty"`
}

type PackageCommentsRule struct {
	Severity         string `json:"severity" yaml:"severity" toml:"severity"`
	RequireTopOfFile *bool  `json:"requireTopOfFile,omitempty" yaml:"requireTopOfFile,omitempty" toml:"requireTopOfFile,omitempty"`
}

type BannedCharsRule struct {
	Severity string   `json:"severity" yaml:"severity" toml:"severity"`
	Chars    []string `json:"chars" yaml:"chars" toml:"chars"`
}

type AmbiguousReturnsRule struct {
	Severity           string `json:"severity" yaml:"severity" toml:"severity"`
	MaxUnnamedSameType *int   `json:"maxUnnamedSameType,omitempty" yaml:"maxUnnamedSameType,omitempty" toml:"maxUnnamedSameType,omitempty"`
}

type DisallowedPackagesRule struct {
	Severity string   `json:"severity" yaml:"severity" toml:"severity"`
	Packages []string `json:"packages" yaml:"packages" toml:"packages"`
}

type ReceiverNamesRule struct {
	Severity string `json:"severity" yaml:"severity" toml:"severity"`
	MaxSize  *int   `json:"maxSize,omitempty" yaml:"maxSize,omitempty" toml:"maxSize,omitempty"`
}

const (
	// ERRORS

	NoErrorShadowingID uint16 = iota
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

	UnusedReceiverID
	UnusedParamsID
	EmptyBlockID
	AmbiguousReturnID
	BoolLiteralExpressionsID

	// COMPLEXITY

	MaxFuncLinesID
	MaxLineLengthID
	MaxNestingDepthID
	CyclomaticComplexityID

	// NAMING

	ReceiverNameID
	ExportedIdentifiersID
	ImportedIdentifiersID

	// STYLE

	PreferIncDecID

	// SUPPRESSION

	UnusedSuppressionID
	MisplacedFileWideIgnoreID

	// PARSING

	ParseErrorID
)
