package linter

import "github.com/serenitysz/serenity/internal/rules"

// newConfig returns a config with the rules in set, on top of their defaults, and no other.
func newConfig(set rules.RuleSet, cached bool) *rules.Config {
	return &rules.Config{
		Linter: rules.LinterConfig{Rules: rules.RuleSet{}.With(set)},
		Cache:  rules.CacheConfig{Off: rules.Off(!cached)},
	}
}

// warn returns the settings that turn on the rules with these names.
func warn(names ...string) rules.RuleSet {
	set := rules.RuleSet{}
	for _, name := range names {
		set[name] = &rules.RuleConfig{Severity: "warn"}
	}

	return set
}
