package rules

import (
	"cmp"
	"reflect"
	"slices"
	"strings"
)

// RuleMetadata is what is known of a rule without running it.
type RuleMetadata struct {
	ID   uint16
	Name string
	// Group and Summary are what explain, the schema and the documentation say of a rule.
	Group, Summary string
	// Message is that of its issues. AppendMessage says how it is written.
	Message string
	// Preset is the smallest preset that has the rule. One without any does nothing until a config
	// says what it is about, with the first of its settings.
	Preset string
	// Fixes has the flags of the fixes that the rule reports, and Unsafe says why some are unsafe.
	Fixes  uint8
	Unsafe string
	// Comments is set when the rule needs the comments of a file.
	Comments bool
	// Defaults has what the config can leave out. Its severity is warn unless the rule says another.
	Defaults RuleConfig
	// Settings are the keys that not every rule has.
	Settings []Setting
	// Wrong is code with an issue, and Right is how it should be. With has the settings that they are
	// for, as JSON, when these are not the defaults.
	Wrong, Right, With string
	// Same has the rules of other linters that find the same, and Similar those that look for
	// something close to it.
	Same, Similar []string
}

// Setting is a key of RuleConfig that only some rules have.
type Setting struct {
	Key, Summary string
	// Values has the tags that say what this rule takes, when that is less than the field does.
	Values reflect.StructTag
	// Example is a value to show, as JSON, when there is no default.
	Example string
}

// The presets, from the smallest one. Each has the rules of the ones before it.
const (
	Recommended = "recommended"
	Strict      = "strict"
	All         = "all"
)

// Presets returns the names of the presets, from the smallest one.
func Presets() []string { return []string{Recommended, Strict, All} }

// In reports whether a preset has the rule.
func (m *RuleMetadata) In(preset string) bool {
	smallest := slices.Index(Presets(), m.Preset)
	return smallest >= 0 && smallest <= slices.Index(Presets(), preset)
}

// Setting returns the setting with a key, or nil when the rule does not have it.
func (m *RuleMetadata) Setting(key string) *Setting {
	for i := range m.Settings {
		if m.Settings[i].Key == key {
			return &m.Settings[i]
		}
	}

	return nil
}

// Needs returns the key of the setting that the rule does nothing without, or "".
func (m *RuleMetadata) Needs() string {
	if m.Preset != "" {
		return ""
	}

	return m.Settings[0].Key
}

// AlwaysOn is the group of the diagnostics that no config has, since nothing turns them off.
const AlwaysOn = "Always on"

// groups has the rules of each group, in the order of a list of all.
var groups = [...]struct {
	name  string
	rules []RuleMetadata
}{
	{"Errors", errorRules},
	{"Imports", importRules},
	{"Best practices", practiceRules},
	{"Correctness", correctnessRules},
	{"Concurrency", concurrencyRules},
	{"Complexity", complexityRules},
	{"Naming", namingRules},
	{"Comments", commentRules},
	{"Style", styleRules},
	{AlwaysOn, alwaysOn},
}

// registry has the rules by id.
var registry = func() (all [ruleIDLimit]*RuleMetadata) {
	for _, group := range groups {
		for i := range group.rules {
			rule := &group.rules[i]
			rule.Group = group.name
			rule.Defaults.Severity = cmp.Or(rule.Defaults.Severity, "warn")
			all[rule.ID] = rule
		}
	}

	return all
}()

// AllRules returns what is known of every rule, in the order of a list of all.
func AllRules() []*RuleMetadata {
	all := make([]*RuleMetadata, 0, len(registry))

	for _, group := range groups {
		for i := range group.rules {
			all = append(all, &group.rules[i])
		}
	}

	return all
}

// GetMetadata returns what is known of a rule, or false when no rule has the id.
func GetMetadata(id uint16) (*RuleMetadata, bool) {
	if int(id) >= len(registry) || registry[id] == nil {
		return nil, false
	}

	return registry[id], true
}

// RuleNamed returns what is known of the rule with a name, or nil when no config can have it.
func RuleNamed(name string) *RuleMetadata {
	if id, ok := lintRules()[name]; ok {
		return registry[id]
	}

	return nil
}

// Replacing returns the rules that find what one of another linter does, by a name such as "funlen",
// "S1002" or "revive defer": those that find the same, or part of it, and those that are only close.
func Replacing(name string) (same, similar []*RuleMetadata) {
	is := func(other string) bool {
		return strings.EqualFold(other, name) || strings.EqualFold(other[strings.LastIndexByte(other, ' ')+1:], name)
	}

	for _, rule := range AllRules() {
		if slices.ContainsFunc(rule.Same, is) {
			same = append(same, rule)
		} else if slices.ContainsFunc(rule.Similar, is) {
			similar = append(similar, rule)
		}
	}

	return same, similar
}

// RuleIDLimit is one more than the largest rule id, for tables indexed by rule id.
func RuleIDLimit() int { return int(ruleIDLimit) }
