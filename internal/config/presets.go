package config

import (
	"os"

	"github.com/serenitysz/serenity/internal/rules"
)

// The values of linter.preset. The third one is none.
const (
	Recommended = "recommended"
	Strict      = "strict"
)

const (
	// defaultMaxIssues is how many issues a run reports when the config does not say. GitHub gets all.
	defaultMaxIssues = 20
	// strictMaxParams is the only limit of the strict preset that is not the default one.
	strictMaxParams = 4
)

// Default returns the config of a run without a config file.
func Default() *rules.Config { return resolve(base()) }

// OnGitHub reports whether this is a step of a GitHub Actions workflow, whose output people read later
// in its pages. An AI agent in there reads it right away, as in a terminal.
func OnGitHub() bool {
	return os.Getenv("GITHUB_ACTIONS") == "true" && os.Getenv("AI_AGENT") == ""
}

// base returns what a config file starts from: a key that the file leaves out has its value here.
func base() *rules.Config {
	cfg := &rules.Config{
		Linter: rules.LinterConfig{Preset: Recommended},
		Files:  rules.FilesConfig{Generated: rules.GeneratedSkip},
		Issues: rules.IssuesConfig{Max: defaultMaxIssues, FailOn: rules.DefaultFailOn.String()},
	}

	if OnGitHub() {
		cfg.Issues.Max = 0
	}

	return cfg
}

// resolve leaves out the parts of cfg that it turns off, and puts its rules on top of the preset.
func resolve(cfg *rules.Config) *rules.Config {
	if cfg.Files.Off {
		cfg.Files = base().Files
	}

	if cfg.Issues.Off {
		cfg.Issues = base().Issues
	}

	if cfg.Git.Off {
		cfg.Git = base().Git
	}

	cfg.Linter.Rules = PresetRules(cfg.Linter.Preset).With(cfg.Linter.Rules)

	return cfg
}

// PresetRules returns the rules of a preset. strict has all of them, as errors, but the one that
// needs to know which packages it is about.
func PresetRules(preset string) rules.RuleSet {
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
