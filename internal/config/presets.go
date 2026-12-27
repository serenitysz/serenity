package config

import (
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/utils"
	"github.com/serenitysz/serenity/internal/version"
)

// defaultIssueLimit is how many issues a run reports when the config does not say.
const defaultIssueLimit uint16 = 20

// Default returns the config of a run without a config file, before ApplyRecommended. It is
// also what a config file starts from: a key that the file leaves out has its value here.
func Default() *rules.LinterOptions {
	return &rules.LinterOptions{
		Linter: rules.LinterRules{
			Use:    true,
			Rules:  rules.LinterRulesGroup{UseRecommended: utils.Ptr(true)},
			Issues: &rules.LinterIssuesOptions{Use: true, Max: defaultIssueLimit},
		},
		Performance: &rules.PerformanceOptions{Use: true, Caching: utils.Ptr(true)},
	}
}

// The files that init writes. They hold only what differs from Default, and the preset.
const (
	recommendedFile = `{
	"$schema": "` + schemaURL + `",
	"linter": {
		"rules": {
			"recommended": true
		}
	}` + autofixMark + `
}
`

	strictFile = `{
	"$schema": "` + schemaURL + `",
	"linter": {
		"issues": { "max": 10 },
		"rules": {
			"recommended": false,
			"errors": {
				"errorStringFormat": "error",
				"errorNotWrapped": "error"
			},
			"imports": {
				"noDotImports": "error",
				"disallowedPackages": { "severity": "error", "packages": ["log"] }
			},
			"bestPractices": {
				"noDeferInLoop": "error",
				"useContextInFirstParam": "error",
				"noBareReturns": "error",
				"noMagicNumbers": "error",
				"useSliceCapacity": "error",
				"avoidEmptyStructs": "error",
				"alwaysPreferConst": "error",
				"maxParams": { "severity": "error", "max": 4 }
			},
			"correctness": {
				"emptyBlock": "error"
			},
			"complexity": {
				"maxFuncLines": { "severity": "error", "max": 40 },
				"maxLineLength": { "severity": "error", "max": 80 }
			},
			"naming": {
				"receiverNames": { "severity": "error", "maxSize": 1 },
				"exportedIdentifiers": { "severity": "error", "pattern": "^[A-Z][A-Za-z0-9]*$" },
				"importedIdentifiers": { "severity": "error", "pattern": "^[a-z][a-z0-9]*$" }
			}
		}
	}` + autofixMark + `
}
`

	schemaURL = version.DocsURL + "schema.json"

	// autofixMark is where a file turns autofix on.
	autofixMark = "\x00"
	autofixOn   = `,
	"assistance": { "autofix": true }`
)

// ApplyRecommended adds the rules of the recommended preset, unless the config turns it off.
// The preset only picks rules: files change with --write or an explicit assistance.autofix. A
// rule the config sets keeps its settings, and takes from the preset those it leaves out.
func ApplyRecommended(cfg *rules.LinterOptions) {
	if cfg.Linter.Rules.UseRecommended == nil || !*cfg.Linter.Rules.UseRecommended {
		return
	}

	group := &cfg.Linter.Rules

	if group.Imports == nil {
		group.Imports = &rules.ImportRulesGroup{Use: true}
	}

	defaultRule(&group.Imports.NoDotImports, "error")

	if group.BestPractices == nil {
		group.BestPractices = &rules.BestPracticesRulesGroup{Use: true}
	}

	recommendBestPractices(group.BestPractices)

	if group.Complexity == nil {
		group.Complexity = &rules.ComplexityRulesGroup{Use: true}
	}

	defaultLimit(&group.Complexity.MaxFuncLines, rules.DefaultMaxFuncLines)
}

func recommendBestPractices(bp *rules.BestPracticesRulesGroup) {
	defaultRule(&bp.UseContextInFirstParam, "warn")
	defaultLimit(&bp.MaxParams, rules.DefaultMaxParams)
	defaultRule(&bp.AvoidEmptyStructs, "warn")
	defaultRule(&bp.NoMagicNumbers, "warn")
	defaultRule(&bp.AlwaysPreferConst, "warn")
	defaultRule(&bp.NoDeferInLoop, "error")
	defaultRule(&bp.UseSliceCapacity, "warn")
	defaultRule(&bp.NoBareReturns, "error")
}

// defaultRule gives a rule the severity of the preset, unless the config sets one.
func defaultRule(rule **rules.LinterBaseRule, severity string) {
	if *rule == nil {
		*rule = &rules.LinterBaseRule{}
	}

	if (*rule).Severity == "" {
		(*rule).Severity = severity
	}
}

// defaultLimit gives a rule with a limit the settings of the preset that the config leaves out.
func defaultLimit(rule **rules.AnyMaxValueBasedRule, limit uint16) {
	if *rule == nil {
		*rule = &rules.AnyMaxValueBasedRule{}
	}

	if (*rule).Severity == "" {
		(*rule).Severity = "warn"
	}

	if (*rule).Max == nil {
		(*rule).Max = utils.Ptr(limit)
	}
}
