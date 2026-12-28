package rules

import (
	"regexp"
	"slices"
)

// Patterns are regular expressions from a config, which are valid: one with others is not accepted.
type Patterns []*regexp.Regexp

// CompilePatterns reads regular expressions.
func CompilePatterns(list []string) Patterns {
	all := make(Patterns, len(list))
	for i, pattern := range list {
		all[i] = regexp.MustCompile(pattern)
	}

	return all
}

// Match reports whether one of the patterns matches a name.
func (p Patterns) Match(name string) bool {
	return slices.ContainsFunc(p, func(re *regexp.Regexp) bool { return re.MatchString(name) })
}
