package config

import (
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/utils"
	"github.com/serenitysz/serenity/internal/version"
)

// Limits written by init and by the strict preset.
const (
	// maxFileSize skips Go files over 1 MiB, which are almost always generated.
	maxFileSize int64 = 1 << 20

	initIssueLimit   uint16 = 20
	strictIssueLimit uint16 = 10

	strictMaxParams       uint16 = 4
	strictMaxFuncLines    uint16 = 40
	strictMaxLineLength   uint16 = 80
	strictMaxNesting      uint16 = 3
	strictMaxCyclomatic   uint16 = 8
	strictReceiverMaxSize        = 1
)

func GenDefaultConfig(autofix *bool) *rules.LinterOptions {
	config := rules.LinterOptions{
		File: &rules.GoFileOptions{
			MaxFileSize: utils.Ptr(maxFileSize),
			Exclude:     &[]string{"**/vendor/**", "**/*.test.go"},
		},
		Schema: "https://raw.githubusercontent.com/serenitysz/schema/main/versions/" + version.Version + ".json",
		Linter: rules.LinterRules{
			Use: true,
			Rules: rules.LinterRulesGroup{
				UseRecommended: utils.Ptr(true),
			},
			Issues: &rules.LinterIssuesOptions{
				Use: true,
				Max: initIssueLimit,
			},
		},
		Performance: &rules.PerformanceOptions{
			Use:     true,
			Caching: utils.Ptr(true),
		},
		Assistance: &rules.AssistanceOptions{
			AutoFix: autofix,
			Use:     true,
		},
	}

	return &config
}

func GenStrictDefaultConfig(autofix *bool) *rules.LinterOptions {
	return &rules.LinterOptions{
		Schema: "https://raw.githubusercontent.com/serenitysz/schema/main/versions/" + version.Version + ".json",
		File: &rules.GoFileOptions{
			MaxFileSize: utils.Ptr(maxFileSize),
			Exclude:     &[]string{"**/vendor/**", "**/*.test.go"},
		},
		Linter: rules.LinterRules{
			Use: true,
			Issues: &rules.LinterIssuesOptions{
				Use: true,
				Max: strictIssueLimit,
			},
			Rules: rules.LinterRulesGroup{
				UseRecommended: utils.Ptr(false),
				Errors:         strictErrorRules(),
				Imports:        strictImportRules(),
				BestPractices:  strictBestPractices(),
				Correctness:    strictCorrectness(),
				Complexity:     strictComplexity(),
				Naming:         strictNaming(),
			},
		},
		Performance: &rules.PerformanceOptions{
			Use:     true,
			Caching: utils.Ptr(true),
		},
		Assistance: &rules.AssistanceOptions{
			AutoFix: autofix,
			Use:     true,
		},
	}
}

// strict returns a rule of the strict preset: every rule there reports an error.
func strict() *rules.LinterBaseRule {
	return &rules.LinterBaseRule{Severity: "error"}
}

// strictLimit returns a limit rule of the strict preset.
func strictLimit(limit uint16) *rules.AnyMaxValueBasedRule {
	return &rules.AnyMaxValueBasedRule{Severity: "error", Max: utils.Ptr(limit)}
}

func strictErrorRules() *rules.ErrorHandlingRulesGroup {
	return &rules.ErrorHandlingRulesGroup{
		Use:               true,
		NoErrorShadowing:  strict(),
		ErrorStringFormat: strict(),
		ErrorNotWrapped:   strict(),
	}
}

func strictImportRules() *rules.ImportRulesGroup {
	return &rules.ImportRulesGroup{
		Use:          true,
		NoDotImports: strict(),
		DisallowedPackages: &rules.DisallowedPackagesRule{
			Severity: "error",
			Packages: []string{"log"},
		},
	}
}

func strictBestPractices() *rules.BestPracticesRulesGroup {
	return &rules.BestPracticesRulesGroup{
		Use:                    true,
		NoDeferInLoop:          strict(),
		UseContextInFirstParam: strict(),
		NoBareReturns:          strict(),
		NoMagicNumbers:         strict(),
		UseSliceCapacity:       strict(),
		AvoidEmptyStructs:      strict(),
		AlwaysPreferConst:      strict(),
		MaxParams:              strictLimit(strictMaxParams),
	}
}

func strictCorrectness() *rules.CorrectnessRulesGroup {
	return &rules.CorrectnessRulesGroup{
		Use:            true,
		UnusedReceiver: strict(),
		UnusedParams:   strict(),
		EmptyBlock:     strict(),
	}
}

func strictComplexity() *rules.ComplexityRulesGroup {
	return &rules.ComplexityRulesGroup{
		Use:                  true,
		MaxFuncLines:         strictLimit(strictMaxFuncLines),
		MaxLineLength:        strictLimit(strictMaxLineLength),
		MaxNestingDepth:      strictLimit(strictMaxNesting),
		CyclomaticComplexity: strictLimit(strictMaxCyclomatic),
	}
}

func strictNaming() *rules.NamingRulesGroup {
	return &rules.NamingRulesGroup{
		Use: true,
		ReceiverNames: &rules.ReceiverNamesRule{
			Severity: "error",
			MaxSize:  utils.Ptr(strictReceiverMaxSize),
		},
		ExportedIdentifiers: &rules.AnyPatternBasedRule{
			Severity: "error",
			Pattern:  utils.Ptr("^[A-Z][A-Za-z0-9]*$"),
		},
		ImportedIdentifiers: &rules.AnyPatternBasedRule{
			Severity: "error",
			Pattern:  utils.Ptr("^[a-z][a-z0-9]*$"),
		},
	}
}

func ApplyRecommended(cfg *rules.LinterOptions) {
	if cfg.Linter.Rules.UseRecommended == nil || !*cfg.Linter.Rules.UseRecommended {
		return
	}

	// The preset only picks rules. Files change with --write or an explicit
	// assistance.autofix, never because a preset was chosen. A rule the config sets keeps
	// its settings.
	group := &cfg.Linter.Rules

	if group.Imports == nil {
		group.Imports = &rules.ImportRulesGroup{}
	}

	group.Imports.Use = true
	defaultRule(&group.Imports.NoDotImports, "error")

	if group.BestPractices == nil {
		group.BestPractices = &rules.BestPracticesRulesGroup{}
	}

	recommendBestPractices(group.BestPractices)

	if group.Complexity == nil {
		group.Complexity = &rules.ComplexityRulesGroup{}
	}

	group.Complexity.Use = true

	if group.Complexity.MaxFuncLines == nil {
		group.Complexity.MaxFuncLines = &rules.AnyMaxValueBasedRule{Severity: "warn"}
	}

	if group.Complexity.MaxFuncLines.Max == nil {
		group.Complexity.MaxFuncLines.Max = utils.Ptr(uint16(rules.DefaultMaxFuncLines))
	}
}

func recommendBestPractices(bp *rules.BestPracticesRulesGroup) {
	bp.Use = true

	defaultRule(&bp.UseContextInFirstParam, "warn")

	if bp.MaxParams == nil {
		bp.MaxParams = &rules.AnyMaxValueBasedRule{
			Max:      utils.Ptr(uint16(rules.DefaultMaxParams)),
			Severity: "warn",
		}
	}

	defaultRule(&bp.AvoidEmptyStructs, "warn")
	defaultRule(&bp.NoMagicNumbers, "warn")
	defaultRule(&bp.AlwaysPreferConst, "warn")
	defaultRule(&bp.NoDeferInLoop, "error")
	defaultRule(&bp.UseSliceCapacity, "warn")
	defaultRule(&bp.NoBareReturns, "error")
}

// defaultRule turns on a rule the config leaves out, with the given severity.
func defaultRule(rule **rules.LinterBaseRule, severity string) {
	if *rule == nil {
		*rule = &rules.LinterBaseRule{Severity: severity}
	}
}
