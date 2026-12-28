package config

import (
	"os"

	"github.com/serenitysz/serenity/internal/rules"
)

// NoPreset is the value of linter.preset without any rule. The others are those of rules.Presets.
const NoPreset = "none"

const (
	// defaultMaxIssues is how many issues a run reports when the config does not say. GitHub gets all.
	defaultMaxIssues = 20
	// strictMaxParams is the only limit of strict and all that is not the default one.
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
		Linter: rules.LinterConfig{Preset: rules.Recommended},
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

// PresetRules returns the rules of a preset. But for those of recommended, all are errors.
func PresetRules(preset string) rules.RuleSet {
	var severity string
	if preset != rules.Recommended {
		severity = "error"
	}

	set := rules.RuleSet{}

	for _, rule := range rules.AllRules() {
		if rule.In(preset) {
			set[rule.Name] = rules.RuleConfig{Severity: severity}
		}
	}

	if rule, ok := set["max-params"]; ok && severity != "" {
		rule.Max = new(uint16(strictMaxParams))
		set["max-params"] = rule
	}

	return rules.RuleSet{}.With(set)
}
