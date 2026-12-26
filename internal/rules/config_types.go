package rules

// The config file's schema.

type LinterOptions struct {
	Linter      LinterRules         `json:"linter"`
	File        *GoFileOptions      `json:"go,omitempty"`
	Git         *GitOptions         `json:"git,omitempty"`
	Schema      string              `json:"$schema"`
	Extends     *[]string           `json:"extends,omitempty"`
	Assistance  *AssistanceOptions  `json:"assistance,omitempty"`
	Performance *PerformanceOptions `json:"performance,omitempty"`

	// Root is the directory that rule exclude patterns are relative to: the config file's
	// directory, or the working directory when there is no config file.
	Root string `json:"-"`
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

// LintsGenerated reports whether generated files are linted instead of skipped.
func (l *LinterOptions) LintsGenerated() bool {
	return l != nil && l.File != nil && l.File.Generated == GeneratedLint
}

type GitOptions struct {
	Use         bool    `json:"use"`
	Ignore      *bool   `json:"ignore,omitempty"`
	ChangedOnly *bool   `json:"changedOnly,omitempty"`
	StagedOnly  *bool   `json:"stagedOnly,omitempty"`
	Branch      *string `json:"branch,omitempty"`
	Root        *string `json:"root,omitempty"`
}

type GoFileOptions struct {
	Exclude     *[]string `json:"exclude,omitempty"`
	MaxFileSize *int64    `json:"maxFileSize,omitempty"`
	// Generated is what to do with generated files: GeneratedSkip (the default) or GeneratedLint.
	Generated string `json:"generated,omitempty"`
}

// Values of go.generated.
const (
	GeneratedSkip = "skip"
	GeneratedLint = "lint"
)

type PerformanceOptions struct {
	Use     bool  `json:"use,omitempty"`
	Threads *int  `json:"threads,omitempty"`
	Caching *bool `json:"caching,omitempty"`
}

type AssistanceOptions struct {
	Use     bool  `json:"use,omitempty"`
	AutoFix *bool `json:"autofix,omitempty"`
}

type LinterRules struct {
	Use    bool                 `json:"use"`
	Rules  LinterRulesGroup     `json:"rules"`
	Issues *LinterIssuesOptions `json:"issues,omitempty"`
	// FailOn is the lowest severity that makes `serenity check` exit with 1: error, warn, info or never.
	FailOn string `json:"failOn,omitempty"`
}

type LinterIssuesOptions struct {
	Use bool   `json:"use"`
	Max uint16 `json:"max"`
}

type LinterBaseRule struct {
	Severity string    `json:"severity"`
	Exclude  *[]string `json:"exclude,omitempty"`
}

type AnyMaxValueBasedRule struct {
	Severity string    `json:"severity"`
	Exclude  *[]string `json:"exclude,omitempty"`
	Max      *uint16   `json:"max,omitempty"`
}

type AnyPatternBasedRule struct {
	Severity string    `json:"severity"`
	Exclude  *[]string `json:"exclude,omitempty"`
	Pattern  *string   `json:"pattern,omitempty"`
}

type LinterRulesGroup struct {
	UseRecommended *bool                    `json:"recommended,omitempty"`
	Errors         *ErrorHandlingRulesGroup `json:"errors,omitempty"`
	Imports        *ImportRulesGroup        `json:"imports,omitempty"`
	BestPractices  *BestPracticesRulesGroup `json:"bestPractices,omitempty"`
	Correctness    *CorrectnessRulesGroup   `json:"correctness,omitempty"`
	Complexity     *ComplexityRulesGroup    `json:"complexity,omitempty"`
	Naming         *NamingRulesGroup        `json:"naming,omitempty"`
	Style          *StyleRulesGroup         `json:"style,omitempty"`
}

type ErrorHandlingRulesGroup struct {
	Use               bool            `json:"use"`
	NoErrorShadowing  *LinterBaseRule `json:"noErrorShadowing,omitempty"`
	ErrorStringFormat *LinterBaseRule `json:"errorStringFormat,omitempty"`
	ErrorNotWrapped   *LinterBaseRule `json:"errorNotWrapped,omitempty"`
}

type ImportRulesGroup struct {
	Use                  bool                    `json:"use"`
	NoDotImports         *LinterBaseRule         `json:"noDotImports,omitempty"`
	DisallowedPackages   *DisallowedPackagesRule `json:"disallowedPackages,omitempty"`
	RedundantImportAlias *LinterBaseRule         `json:"redundantImportAlias,omitempty"`
}

type BestPracticesRulesGroup struct {
	Use                    bool                  `json:"use"`
	SimplifyBooleanReturn  *LinterBaseRule       `json:"simplifyBooleanReturn,omitempty"`
	GetMustReturnValue     *LinterBaseRule       `json:"getMustReturnValue,omitempty"`
	PreferEarlyReturn      *LinterBaseRule       `json:"preferEarlyReturn,omitempty"`
	RedundantErrorCheck    *LinterBaseRule       `json:"redundantErrorCheck,omitempty"`
	NoDeferInLoop          *LinterBaseRule       `json:"noDeferInLoop,omitempty"`
	UseContextInFirstParam *LinterBaseRule       `json:"useContextInFirstParam,omitempty"`
	NoBareReturns          *LinterBaseRule       `json:"noBareReturns,omitempty"`
	NoMagicNumbers         *LinterBaseRule       `json:"noMagicNumbers,omitempty"`
	UseSliceCapacity       *LinterBaseRule       `json:"useSliceCapacity,omitempty"`
	MaxParams              *AnyMaxValueBasedRule `json:"maxParams,omitempty"`
	AvoidEmptyStructs      *LinterBaseRule       `json:"avoidEmptyStructs,omitempty"`
	AlwaysPreferConst      *LinterBaseRule       `json:"alwaysPreferConst,omitempty"`
}

type CorrectnessRulesGroup struct {
	Use                    bool                  `json:"use"`
	UnusedReceiver         *LinterBaseRule       `json:"unusedReceiver,omitempty"`
	UnusedParams           *LinterBaseRule       `json:"unusedParams,omitempty"`
	EmptyBlock             *LinterBaseRule       `json:"emptyBlock,omitempty"`
	BoolLiteralExpressions *LinterBaseRule       `json:"boolLiteralExpressions,omitempty"`
	AmbiguousReturns       *AmbiguousReturnsRule `json:"ambiguousReturns,omitempty"`
}

type ComplexityRulesGroup struct {
	Use                  bool                  `json:"use"`
	MaxFuncLines         *AnyMaxValueBasedRule `json:"maxFuncLines,omitempty"`
	MaxLineLength        *AnyMaxValueBasedRule `json:"maxLineLength,omitempty"`
	MaxNestingDepth      *AnyMaxValueBasedRule `json:"maxNestingDepth,omitempty"`
	CyclomaticComplexity *AnyMaxValueBasedRule `json:"cyclomaticComplexity,omitempty"`
}

type NamingRulesGroup struct {
	Use                 bool                 `json:"use"`
	ReceiverNames       *ReceiverNamesRule   `json:"receiverNames,omitempty"`
	ExportedIdentifiers *AnyPatternBasedRule `json:"exportedIdentifiers,omitempty"`
	ImportedIdentifiers *AnyPatternBasedRule `json:"importedIdentifiers,omitempty"`
	BannedChars         *BannedCharsRule     `json:"bannedChars,omitempty"`
}

type StyleRulesGroup struct {
	Use             bool                  `json:"use"`
	PreferIncDec    *LinterBaseRule       `json:"preferIncDec,omitempty"`
	MaxLineLength   *AnyMaxValueBasedRule `json:"maxLineLength,omitempty"`
	PackageComments *PackageCommentsRule  `json:"packageComments,omitempty"`
	CommentSpacing  *CommentSpacingRule   `json:"commentSpacing,omitempty"`
	FileHeader      *FileHeaderRule       `json:"fileHeader,omitempty"`
}

type FileHeaderRule struct {
	Severity     string    `json:"severity"`
	Exclude      *[]string `json:"exclude,omitempty"`
	Header       string    `json:"header"`
	AllowShebang *bool     `json:"allowShebang,omitempty"`
}

type CommentSpacingRule struct {
	Severity   string    `json:"severity"`
	Exclude    *[]string `json:"exclude,omitempty"`
	Exceptions *[]string `json:"exceptions,omitempty"`
}

type PackageCommentsRule struct {
	Severity         string    `json:"severity"`
	Exclude          *[]string `json:"exclude,omitempty"`
	RequireTopOfFile *bool     `json:"requireTopOfFile,omitempty"`
}

type BannedCharsRule struct {
	Severity string    `json:"severity"`
	Exclude  *[]string `json:"exclude,omitempty"`
	Chars    []string  `json:"chars"`
}

type AmbiguousReturnsRule struct {
	Severity           string    `json:"severity"`
	Exclude            *[]string `json:"exclude,omitempty"`
	MaxUnnamedSameType *int      `json:"maxUnnamedSameType,omitempty"`
}

type DisallowedPackagesRule struct {
	Severity string    `json:"severity"`
	Exclude  *[]string `json:"exclude,omitempty"`
	Packages []string  `json:"packages"`
}

type ReceiverNamesRule struct {
	Severity string    `json:"severity"`
	Exclude  *[]string `json:"exclude,omitempty"`
	MaxSize  *int      `json:"maxSize,omitempty"`
}
