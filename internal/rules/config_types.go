package rules

// The config file's schema: internal/config reads files by these types and their tags.
//
//   - json is the key.
//   - rule, on the fields of a group, is the rule's name on the command line.
//   - needs, next to it, is the option the rule does nothing without.
//   - enum lists the values a string can have.
//   - check is glob or regexp, for strings that must be one.
//   - min is the lowest value of a number.
//
// A field named Use is true unless the file says otherwise.

type LinterOptions struct {
	Linter      LinterRules         `json:"linter"`
	File        *GoFileOptions      `json:"go,omitempty"`
	Schema      string              `json:"$schema"`
	Performance *PerformanceOptions `json:"performance,omitempty"`

	// Root is the directory that rule exclude patterns are relative to: the config file's
	// directory, or the working directory when there is no config file.
	Root string `json:"-"`
}

// GetMaxIssues returns the limit of issues of a run, or 0 without one.
func (l *LinterOptions) GetMaxIssues() uint16 {
	if l.Linter.Issues != nil && l.Linter.Issues.Use {
		return l.Linter.Issues.Max
	}

	return 0
}

// GetMaxFileSize returns the size from which files are skipped, or 0 without a limit.
func (l *LinterOptions) GetMaxFileSize() int64 {
	if l.File != nil && l.File.MaxFileSize != nil {
		return *l.File.MaxFileSize
	}

	return 0
}

// LintsGenerated reports whether generated files are linted instead of skipped.
func (l *LinterOptions) LintsGenerated() bool {
	return l != nil && l.File != nil && l.File.Generated == GeneratedLint
}

type GoFileOptions struct {
	// Exclude holds patterns of files that no rule checks.
	Exclude *[]string `json:"exclude,omitempty" check:"glob"`
	// MaxFileSize skips larger files, in bytes; 0 means no limit.
	MaxFileSize *int64 `json:"maxFileSize,omitempty" min:"0"`
	// Generated is what to do with generated files: GeneratedSkip (the default) or GeneratedLint.
	Generated string `json:"generated,omitempty" enum:"skip,lint"`
}

// Values of go.generated.
const (
	GeneratedSkip = "skip"
	GeneratedLint = "lint"
)

type PerformanceOptions struct {
	Use     bool  `json:"use,omitempty"`
	Threads *int  `json:"threads,omitempty" min:"0"`
	Caching *bool `json:"caching,omitempty"`
}

type LinterRules struct {
	Use    bool                 `json:"use"`
	Rules  LinterRulesGroup     `json:"rules"`
	Issues *LinterIssuesOptions `json:"issues,omitempty"`
	// FailOn is the lowest severity that makes `serenity check` exit with 1: error, warn, info or never.
	FailOn string `json:"failOn,omitempty" enum:"error,warn,info,never"`
}

type LinterIssuesOptions struct {
	Use bool   `json:"use"`
	Max uint16 `json:"max"`
}

// LinterBaseRule has the settings that every rule takes.
//
// Fix is what the config makes of the fixes of the rule: with safe, --write applies them; with
// unsafe, only --write --unsafe does; with none, nothing does. Without it, each fix is what the
// rule says. A rule that has no fix takes it too, and it changes nothing.
type LinterBaseRule struct {
	Severity string    `json:"severity" enum:"error,warn,info,off"`
	Exclude  *[]string `json:"exclude,omitempty" check:"glob"`
	Fix      string    `json:"fix,omitempty" enum:"none,safe,unsafe"`
}

type AnyMaxValueBasedRule struct {
	Severity string    `json:"severity" enum:"error,warn,info,off"`
	Exclude  *[]string `json:"exclude,omitempty" check:"glob"`
	Fix      string    `json:"fix,omitempty" enum:"none,safe,unsafe"`
	Max      *uint16   `json:"max,omitempty"`
}

type AnyPatternBasedRule struct {
	Severity string    `json:"severity" enum:"error,warn,info,off"`
	Exclude  *[]string `json:"exclude,omitempty" check:"glob"`
	Fix      string    `json:"fix,omitempty" enum:"none,safe,unsafe"`
	Pattern  *string   `json:"pattern,omitempty" check:"regexp"`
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
	ErrorStringFormat *LinterBaseRule `json:"errorStringFormat,omitempty" rule:"use-error-string-format"`
	ErrorNotWrapped   *LinterBaseRule `json:"errorNotWrapped,omitempty" rule:"no-unwrapped-errors"`
}

type ImportRulesGroup struct {
	Use                  bool                    `json:"use"`
	NoDotImports         *LinterBaseRule         `json:"noDotImports,omitempty" rule:"no-dot-imports"`
	DisallowedPackages   *DisallowedPackagesRule `json:"disallowedPackages,omitempty" rule:"no-restricted-imports" needs:"packages"`
	RedundantImportAlias *LinterBaseRule         `json:"redundantImportAlias,omitempty" rule:"no-redundant-import-alias"`
}

type BestPracticesRulesGroup struct {
	Use                    bool                  `json:"use"`
	GetMustReturnValue     *LinterBaseRule       `json:"getMustReturnValue,omitempty" rule:"use-getter-return"`
	NoDeferInLoop          *LinterBaseRule       `json:"noDeferInLoop,omitempty" rule:"no-defer-in-loop"`
	UseContextInFirstParam *LinterBaseRule       `json:"useContextInFirstParam,omitempty" rule:"use-context-first"`
	NoBareReturns          *LinterBaseRule       `json:"noBareReturns,omitempty" rule:"no-bare-returns"`
	NoMagicNumbers         *LinterBaseRule       `json:"noMagicNumbers,omitempty" rule:"no-magic-numbers"`
	UseSliceCapacity       *LinterBaseRule       `json:"useSliceCapacity,omitempty" rule:"use-slice-capacity"`
	MaxParams              *AnyMaxValueBasedRule `json:"maxParams,omitempty" rule:"max-params"`
	AvoidEmptyStructs      *LinterBaseRule       `json:"avoidEmptyStructs,omitempty" rule:"no-empty-structs"`
	AlwaysPreferConst      *LinterBaseRule       `json:"alwaysPreferConst,omitempty" rule:"use-const"`
}

type CorrectnessRulesGroup struct {
	Use                    bool                  `json:"use"`
	EmptyBlock             *LinterBaseRule       `json:"emptyBlock,omitempty" rule:"no-empty-blocks"`
	BoolLiteralExpressions *LinterBaseRule       `json:"boolLiteralExpressions,omitempty" rule:"no-bool-literal-compare"`
	AmbiguousReturns       *AmbiguousReturnsRule `json:"ambiguousReturns,omitempty" rule:"no-ambiguous-returns"`
}

type ComplexityRulesGroup struct {
	Use           bool                  `json:"use"`
	MaxFuncLines  *AnyMaxValueBasedRule `json:"maxFuncLines,omitempty" rule:"max-func-lines"`
	MaxLineLength *AnyMaxValueBasedRule `json:"maxLineLength,omitempty" rule:"max-line-length"`
}

type NamingRulesGroup struct {
	Use                 bool                 `json:"use"`
	ReceiverNames       *ReceiverNamesRule   `json:"receiverNames,omitempty" rule:"max-receiver-name-length"`
	ExportedIdentifiers *AnyPatternBasedRule `json:"exportedIdentifiers,omitempty" rule:"use-exported-name-pattern" needs:"pattern"`
	ImportedIdentifiers *AnyPatternBasedRule `json:"importedIdentifiers,omitempty" rule:"use-import-alias-pattern"`
}

type StyleRulesGroup struct {
	Use          bool            `json:"use"`
	PreferIncDec *LinterBaseRule `json:"preferIncDec,omitempty" rule:"use-inc-dec"`
}

type AmbiguousReturnsRule struct {
	Severity           string    `json:"severity" enum:"error,warn,info,off"`
	Exclude            *[]string `json:"exclude,omitempty" check:"glob"`
	Fix                string    `json:"fix,omitempty" enum:"none,safe,unsafe"`
	MaxUnnamedSameType *int      `json:"maxUnnamedSameType,omitempty" min:"1"`
}

type DisallowedPackagesRule struct {
	Severity string    `json:"severity" enum:"error,warn,info,off"`
	Exclude  *[]string `json:"exclude,omitempty" check:"glob"`
	Fix      string    `json:"fix,omitempty" enum:"none,safe,unsafe"`
	Packages []string  `json:"packages"`
}

type ReceiverNamesRule struct {
	Severity string    `json:"severity" enum:"error,warn,info,off"`
	Exclude  *[]string `json:"exclude,omitempty" check:"glob"`
	Fix      string    `json:"fix,omitempty" enum:"none,safe,unsafe"`
	MaxSize  *int      `json:"maxSize,omitempty" min:"1"`
}

// SeverityOff is the severity of a rule that the config turns off.
const SeverityOff = "off"

// On reports whether the config sets the rule to anything but off.
func (r *LinterBaseRule) On() bool { return r != nil && r.Severity != SeverityOff }

// On reports whether the config sets the rule to anything but off.
func (r *AnyMaxValueBasedRule) On() bool { return r != nil && r.Severity != SeverityOff }

// On reports whether the config sets the rule to anything but off.
func (r *AnyPatternBasedRule) On() bool { return r != nil && r.Severity != SeverityOff }

// On reports whether the config sets the rule to anything but off.
func (r *AmbiguousReturnsRule) On() bool { return r != nil && r.Severity != SeverityOff }

// On reports whether the config sets the rule to anything but off.
func (r *DisallowedPackagesRule) On() bool { return r != nil && r.Severity != SeverityOff }

// On reports whether the config sets the rule to anything but off.
func (r *ReceiverNamesRule) On() bool { return r != nil && r.Severity != SeverityOff }
