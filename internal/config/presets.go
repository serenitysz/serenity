package config

import (
	"os"
	"slices"
	"sync"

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
func Default() *rules.Config {
	cfg := defaults()
	cfg.Linter.Rules = PresetRules(cfg.Linter.Preset)

	return cfg
}

// OnGitHub reports whether this is a step of a GitHub Actions workflow, whose output people read later
// in its pages. An AI agent in there reads it right away, as in a terminal.
func OnGitHub() bool {
	return os.Getenv("GITHUB_ACTIONS") == "true" && os.Getenv("AI_AGENT") == ""
}

// defaults returns what a config file starts from: a key that no file has gets its value from here.
func defaults() *rules.Config {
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

// PresetRules returns the rules of a preset, which all configs share. But for those of recommended, all are
// errors.
func PresetRules(preset string) rules.RuleSet {
	if i := slices.Index(rules.Presets(), preset); i >= 0 {
		return presets[i]()
	}

	return nil
}

var presets = [...]func() rules.RuleSet{
	sync.OnceValue(func() rules.RuleSet { return newPreset(rules.Recommended) }),
	sync.OnceValue(func() rules.RuleSet { return newPreset(rules.Strict) }),
	sync.OnceValue(func() rules.RuleSet { return newPreset(rules.All) }),
}

func newPreset(preset string) rules.RuleSet {
	all := slices.DeleteFunc(rules.AllRules(), func(rule *rules.RuleMetadata) bool { return !rule.In(preset) })
	set := make(rules.RuleSet, len(all))

	if preset == rules.Recommended {
		for _, rule := range all {
			set[rule.Name] = &rule.Defaults
		}

		return set
	}

	settings := make([]rules.RuleConfig, len(all))

	for i, rule := range all {
		settings[i] = rule.Defaults
		settings[i].Severity = "error"

		if rule.ID == rules.MaxParamsID {
			settings[i].Max = new(uint16(strictMaxParams))
		}

		set[rule.Name] = &settings[i]
	}

	return set
}
