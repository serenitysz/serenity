package rules

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// Config is a config file. internal/config reads files and writes their JSON Schema by these types
// and their tags:
//
//   - json is the key, and doc says what it is for.
//   - enum lists the values that a string can have.
//   - check is glob, regexp, import or call, for strings that must be one, text for those that cannot be
//     empty, or number for a list of these.
//   - min is the lowest value of a number.
//   - required is on the keys that an object does nothing without: true, or one for keys of which one is
//     enough.
//
// The tags of a list are about each of its items.
type Config struct {
	Schema string       `json:"$schema,omitempty" doc:"The JSON Schema of this file, for editors."`
	Linter LinterConfig `json:"linter" doc:"The rules that run, and where."`
	Files  FilesConfig  `json:"files" doc:"The files that are checked."`
	Issues IssuesConfig `json:"issues" doc:"What a run does with the issues that it finds."`
	Git    GitConfig    `json:"git,omitzero" doc:"How serenity check --changed uses git."`
	Cache  CacheConfig  `json:"cache,omitzero" doc:"The results that Serenity keeps between runs."`

	// Root is the directory of the config file, which the globs are relative to. It is empty
	// without a file.
	Root string `json:"-"`
}

// LinterConfig says which rules run. Once a config is read, Rules has those of the preset too.
type LinterConfig struct {
	Off       Off        `json:"use,omitempty" doc:"Set it to false to check nothing."`
	Preset    string     `json:"preset,omitempty" enum:"recommended,strict,all,none" doc:"The rules to start from. \"recommended\" has those that most projects want. \"strict\" adds those that find bugs, code that can be simpler and unusual names, all as errors. \"all\" also has the ones about limits, comments and style, and \"none\" is empty."`
	Rules     RuleSet    `json:"rules,omitempty" doc:"Rules on top of the preset, by name. Each one is a severity, a number for its limit, or an object."`
	Overrides []Override `json:"overrides,omitempty" doc:"Other rules for some files. All that match a file apply, in order."`
}

// Override changes the rules for the files that one of its globs matches. When several match, they
// apply in order.
type Override struct {
	Off   Off      `json:"use,omitempty" doc:"Set it to false to ignore this override."`
	Files []string `json:"files" check:"glob" required:"true" doc:"The files that it is for: patterns as in .gitignore, relative to the folder of the config."`
	Rules RuleSet  `json:"rules" required:"true" doc:"The rules to change. One that is here is on, unless it says \"off\"."`
}

// FilesConfig says which files are linted.
type FilesConfig struct {
	Off       Off      `json:"use,omitempty" doc:"Set it to false to ignore this block."`
	Exclude   []string `json:"exclude,omitempty" check:"glob" doc:"Files that are not checked, even when the command line names them: patterns as in .gitignore, relative to the folder of the config."`
	MaxSize   int64    `json:"maxSize,omitempty" doc:"Skip the files with more bytes than this. 0 means no limit."`
	Generated string   `json:"generated,omitempty" enum:"skip,lint" doc:"What to do with files that have a \"// Code generated ... DO NOT EDIT.\" line. No fix changes them."`
}

// Values of files.generated.
const (
	GeneratedSkip = "skip"
	GeneratedLint = "lint"
)

// IssuesConfig says what a run makes of the issues.
type IssuesConfig struct {
	Off    Off    `json:"use,omitempty" doc:"Set it to false to ignore this block."`
	Max    uint16 `json:"max" doc:"The most issues that a run reports. 0 means no limit."`
	FailOn string `json:"failOn,omitempty" enum:"error,warn,info,never" doc:"The lowest severity that makes serenity check exit with 1."`
}

// GitConfig says what a run about changes compares the code with.
type GitConfig struct {
	Off  Off    `json:"use,omitempty" doc:"Set it to false to ignore this block."`
	Base string `json:"base,omitempty" doc:"The branch that --changed compares with, such as \"origin/develop\". Without it, that is the default branch of origin."`
}

// CacheConfig has only its use key: a run keeps its results unless it is false.
type CacheConfig struct {
	Off Off `json:"use,omitempty" doc:"Set it to false to run without a cache."`
}

// Off is whether the config turns something off. What a config has is on, so its key, use, can only
// be false.
type Off bool

// MarshalJSON writes the only value that the key can have.
func (Off) MarshalJSON() ([]byte, error) { return []byte("false"), nil }

// RuleConfig is the settings of a rule. Every rule takes those with a doc, and RuleMetadata.Settings
// says which of the others, and what they are for. Without Fix, each fix is what the rule says. A rule
// that has no fix takes it too, and it changes nothing.
type RuleConfig struct {
	Off        Off           `json:"use,omitempty" doc:"Set it to false to turn the rule off and keep its settings."`
	Severity   string        `json:"severity,omitempty" enum:"error,warn,info,off" doc:"How serious an issue is. \"off\" turns the rule off."`
	Max        *uint16       `json:"max,omitempty" min:"1"`
	Min        *uint16       `json:"min,omitempty" min:"1"`
	TabWidth   *uint16       `json:"tabWidth,omitempty" min:"1"`
	Pattern    string        `json:"pattern,omitempty" check:"regexp"`
	Patterns   []TextPattern `json:"patterns,omitempty"`
	Deny       []string      `json:"deny,omitempty" check:"regexp"`
	Packages   Imports       `json:"packages,omitempty" check:"import"`
	Allow      []any         `json:"allow,omitempty"` // numbers, as float64, or strings
	AllowIn    []string      `json:"allowIn,omitempty" check:"regexp"`
	Functions  []string      `json:"functions,omitempty"`
	Skip       []string      `json:"skip,omitempty"`
	Words      []string      `json:"words,omitempty"`
	Characters []string      `json:"characters,omitempty" check:"text"`
	Kinds      []string      `json:"kinds,omitempty"`
	KeepScope  *bool         `json:"keepScope,omitempty"`
	Style      string        `json:"style,omitempty"`
	Fix        string        `json:"fix,omitempty" enum:"none,safe,unsafe" doc:"What applies the fixes of the rule: \"safe\" means --write, \"unsafe\" means --write --unsafe, and \"none\" means nothing."`
}

// Strings returns the strings of a list that can also have numbers.
func Strings(list []any) (all []string) {
	for _, value := range list {
		if s, ok := value.(string); ok {
			all = append(all, s)
		}
	}

	return all
}

// TextPattern says what the texts that some functions get look like.
type TextPattern struct {
	In      string `json:"in" check:"call" required:"true" doc:"The functions that get the text, with commas between them: \"errors.New, fmt.Errorf\". The text is their first argument. \"slog.Log[2]\" is about the third one, and \"mail.Send[0].Subject\" about a field of a struct."`
	Pattern string `json:"pattern,omitempty" check:"regexp" required:"one" doc:"A regular expression that the text has to match."`
	Not     string `json:"not,omitempty" check:"regexp" required:"one" doc:"A regular expression that the text must not match."`
	Message string `json:"message,omitempty" doc:"What to say of a text that is not as it should be."`
}

// String returns the pattern as a line shows it, such as fmt.Errorf ^[^A-Z].
func (p TextPattern) String() string {
	all := p.In

	if p.Pattern != "" {
		all += " " + p.Pattern
	}

	if p.Not != "" {
		all += " not " + p.Not
	}

	return all
}

// Imports has patterns of import paths, each with a message or "". ClosestImport says what they stand for.
type Imports map[string]string

// MarshalJSON writes a list, which is what most configs have, when no package has a message.
func (i Imports) MarshalJSON() ([]byte, error) {
	for _, message := range i {
		if message != "" {
			return json.Marshal(map[string]string(i))
		}
	}

	return json.Marshal(slices.Sorted(maps.Keys(i)))
}

// SeverityOff is the severity that a config turns a rule off with. No RuleConfig has it: reading
// one sets Off instead, so that the rule keeps the severity it has when it is on.
const SeverityOff = "off"

// MarshalJSON writes a rule as a config has it: one with nothing but a severity is a string.
func (r RuleConfig) MarshalJSON() ([]byte, error) {
	type object RuleConfig

	more := object(r)
	if more.Severity = ""; r.Severity != "" && reflect.ValueOf(more).IsZero() {
		return []byte(`"` + r.Severity + `"`), nil
	}

	return json.Marshal(object(r))
}

// Settings returns what the rule has besides its severity, such as "max 5 • fix none", or "".
func (r RuleConfig) Settings() string {
	var all []string

	for field, value := range reflect.ValueOf(r).Fields() {
		key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if key == "use" || key == "severity" || value.IsZero() {
			continue
		}

		switch v := value.Interface().(type) {
		case *bool:
			key += fmt.Sprintf(" %t", *v)
		case *uint16:
			key += fmt.Sprintf(" %d", *v)
		case Imports:
			key += " " + strings.Join(slices.Sorted(maps.Keys(v)), ", ")
		case string:
			key += " " + v
		default: // a list
			var items []string
			for _, item := range value.Seq2() {
				items = append(items, fmt.Sprint(item))
			}

			key += " " + strings.Join(items, ", ")
		}

		all = append(all, key)
	}

	return strings.Join(all, " • ")
}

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
		rule.Min = cmp.Or(set.Min, rule.Min)
		rule.TabWidth = cmp.Or(set.TabWidth, rule.TabWidth)
		rule.Pattern = cmp.Or(set.Pattern, rule.Pattern)
		rule.Deny = orList(set.Deny, rule.Deny)
		rule.Allow = orList(set.Allow, rule.Allow)
		rule.AllowIn = orList(set.AllowIn, rule.AllowIn)
		rule.Skip = orList(set.Skip, rule.Skip)
		rule.AllowIn = orList(set.AllowIn, rule.AllowIn)
		rule.Functions = orList(set.Functions, rule.Functions)
		rule.Skip = orList(set.Skip, rule.Skip)
		rule.Words = orList(set.Words, rule.Words)
		rule.Characters = orList(set.Characters, rule.Characters)
		rule.Patterns = orList(set.Patterns, rule.Patterns)
		rule.Kinds = orList(set.Kinds, rule.Kinds)
		rule.KeepScope = cmp.Or(set.KeepScope, rule.KeepScope)
		rule.Style = cmp.Or(set.Style, rule.Style)

		if set.Packages != nil {
			rule.Packages = set.Packages
		}

		merged[name] = rule
	}

	return merged
}

// orList returns the first of two lists that is one: an empty list is.
func orList[T any](a, b []T) []T {
	if a != nil {
		return a
	}

	return b
}
