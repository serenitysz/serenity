package config

import (
	"slices"

	"github.com/serenitysz/serenity/internal/rules"
)

// The values of linter.preset. The third one is none.
const (
	Recommended = "recommended"
	Strict      = "strict"
)

const (
	// defaultMaxIssues is how many issues a run reports when the config does not say.
	defaultMaxIssues = 20
	// strictMaxParams is the only limit of the strict preset that is not the default one.
	strictMaxParams = 4
)

// Default returns the config of a run without a config file.
func Default() *rules.Config { return resolve(base()) }

// base returns what a config file starts from: a key that the file leaves out has its value here.
func base() *rules.Config {
	return &rules.Config{
		Linter: rules.LinterConfig{Preset: Recommended},
		Files:  rules.FilesConfig{Generated: rules.GeneratedSkip},
		Issues: rules.IssuesConfig{Max: defaultMaxIssues, FailOn: rules.DefaultFailOn.String()},
	}
}

// resolve leaves out the parts of cfg that it turns off, and puts its rules on top of the preset.
func resolve(cfg *rules.Config) *rules.Config {
	if cfg.Files.Off {
		cfg.Files = base().Files
	}

	if cfg.Issues.Off {
		cfg.Issues = base().Issues
	}

	cfg.Linter.Rules = presetRules(cfg.Linter.Preset).With(cfg.Linter.Rules)
	cfg.Linter.Overrides = slices.DeleteFunc(cfg.Linter.Overrides, func(o rules.Override) bool { return bool(o.Off) })

	return cfg
}

// presetRules returns the rules of a preset. strict has all of them, as errors, but the one that
// needs to know which packages it is about.
func presetRules(preset string) rules.RuleSet {
	set := rules.RuleSet{}

	for _, name := range rules.LintRules() {
		switch rule := rules.RuleNamed(name); {
		case preset == Recommended && rule.Recommended:
			set[name] = rules.RuleConfig{}
		case preset == Strict && !rule.Takes("packages"):
			set[name] = rules.RuleConfig{Severity: "error"}
		}
	}

	if preset == Strict {
		set["max-params"] = rules.RuleConfig{Severity: "error", Max: new(uint16(strictMaxParams))}
	}

	return rules.RuleSet{}.With(set)
}
