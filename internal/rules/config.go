package rules

import (
	"cmp"
	"maps"
)

// Config is a config file. internal/config reads files by these types and their tags:
//
//   - json is the key.
//   - enum lists the values that a string can have.
//   - check is glob or regexp, for strings that must be one.
//   - min is the lowest value of a number.
//   - required is on the keys that an object does nothing without.
type Config struct {
	Schema string       `json:"$schema,omitempty"`
	Linter LinterConfig `json:"linter"`
	Files  FilesConfig  `json:"files"`
	Issues IssuesConfig `json:"issues"`
	Cache  CacheConfig  `json:"cache"`

	// Root is the directory of the config file, which the globs are relative to. It is empty
	// without a file.
	Root string `json:"-"`
}

// LinterConfig says which rules run. Once a config is read, Rules has those of the preset too.
type LinterConfig struct {
	Off       Off        `json:"use,omitempty"`
	Preset    string     `json:"preset,omitempty" enum:"recommended,strict,none"`
	Rules     RuleSet    `json:"rules,omitempty"`
	Overrides []Override `json:"overrides,omitempty"`
}

// Override changes the rules for the files that one of its globs matches. When several match, they
// apply in order.
type Override struct {
	Off   Off      `json:"use,omitempty"`
	Files []string `json:"files" check:"glob" required:"true"`
	Rules RuleSet  `json:"rules" required:"true"`
}

// FilesConfig says which files are linted.
type FilesConfig struct {
	Off Off `json:"use,omitempty"`
	// Exclude has globs of files that no rule checks.
	Exclude []string `json:"exclude,omitempty" check:"glob"`
	// MaxSize skips larger files, in bytes; 0 means no limit.
	MaxSize int64 `json:"maxSize,omitempty"`
	// Generated is what to do with generated files: GeneratedSkip or GeneratedLint.
	Generated string `json:"generated,omitempty" enum:"skip,lint"`
}

// Values of files.generated.
const (
	GeneratedSkip = "skip"
	GeneratedLint = "lint"
)

// IssuesConfig says what a run makes of the issues.
type IssuesConfig struct {
	Off Off `json:"use,omitempty"`
	// Max is how many issues a run reports; 0 means no limit.
	Max uint16 `json:"max"`
	// FailOn is the lowest severity that makes serenity check exit with 1.
	FailOn string `json:"failOn,omitempty" enum:"error,warn,info,never"`
}

// CacheConfig has only its use key: a run keeps its results unless it is false.
type CacheConfig struct {
	Off Off `json:"use,omitempty"`
}

// Off is whether the config turns something off. What a config has is on, so its key, use, can only
// be false.
type Off bool

// MarshalJSON writes the only value that the key can have.
func (Off) MarshalJSON() ([]byte, error) { return []byte("false"), nil }

// RuleConfig is the settings of a rule. Every rule takes the first three, and RuleMetadata.Takes
// says which of the others.
//
// Fix is what the config makes of the fixes of the rule: with safe, --write applies them; with
// unsafe, only --write --unsafe does; with none, nothing does. Without it, each fix is what the
// rule says. A rule that has no fix takes it too, and it changes nothing.
type RuleConfig struct {
	Off      Off      `json:"use,omitempty"`
	Severity string   `json:"severity,omitempty" enum:"error,warn,info,off"`
	Fix      string   `json:"fix,omitempty" enum:"none,safe,unsafe"`
	Max      *uint16  `json:"max,omitempty" min:"1"`
	Pattern  string   `json:"pattern,omitempty" check:"regexp"`
	Packages []string `json:"packages,omitempty"`
}

// SeverityOff is the severity that a config turns a rule off with. No RuleConfig has it: reading
// one sets Off instead, so that the rule keeps the severity it has when it is on.
const SeverityOff = "off"

// RuleSet has the settings of rules, by name. A rule that it does not have is off.
type RuleSet map[string]RuleConfig

// On reports whether a rule is on.
func (s RuleSet) On(name string) bool {
	rule, ok := s[name]
	return ok && !bool(rule.Off)
}

// Fixes returns the flags that the fixes of the rules can have. A rule that is off counts when it
// says what its fixes are: another set on top of this one can turn it on.
func (s RuleSet) Fixes() (flags uint8) {
	for name, rule := range s {
		switch {
		case rule.Fix != "":
			flags |= FixFlag(rule.Fix)
		case !bool(rule.Off):
			flags |= RuleNamed(name).Fixes
		}
	}

	return flags
}

// With returns the rules of s with those of over on top. A rule in over is on, unless over turns it
// off. What over leaves out is as in s, or as in the defaults of the rule when s does not have it.
func (s RuleSet) With(over RuleSet) RuleSet {
	merged := make(RuleSet, len(s)+len(over))
	maps.Copy(merged, s)

	for name, set := range over {
		rule, ok := merged[name]
		if !ok {
			rule = RuleNamed(name).Defaults
		}

		rule.Off = set.Off
		rule.Severity = cmp.Or(set.Severity, rule.Severity, "warn")
		rule.Fix = cmp.Or(set.Fix, rule.Fix)
		rule.Max = cmp.Or(set.Max, rule.Max)
		rule.Pattern = cmp.Or(set.Pattern, rule.Pattern)

		if set.Packages != nil {
			rule.Packages = set.Packages
		}

		merged[name] = rule
	}

	return merged
}
