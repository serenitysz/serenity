package naming

import (
	"regexp"
	"regexp/syntax"
	"unicode/utf8"
)

// namePattern matches identifiers against a naming pattern. Patterns shaped like
// ^[A-Z][A-Za-z0-9]*$, the presets' and the usual ones, need no regexp engine: one table of
// the bytes allowed first and one of those allowed after it decide.
type namePattern struct {
	re          *regexp.Regexp
	first, rest *[utf8.RuneSelf]bool
}

// compilePattern reads a pattern that is a valid regular expression: a config with another one is
// not accepted.
func compilePattern(pattern string) *namePattern {
	p := &namePattern{re: regexp.MustCompile(pattern)}

	tree, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return p
	}

	// The four parts of the shape.
	const (
		begin = iota
		class
		repeated
		end
		parts
	)

	if tree.Op != syntax.OpConcat || len(tree.Sub) != parts ||
		tree.Sub[begin].Op != syntax.OpBeginText || tree.Sub[class].Op != syntax.OpCharClass ||
		tree.Sub[repeated].Op != syntax.OpStar || tree.Sub[end].Op != syntax.OpEndText {
		return p
	}

	each := tree.Sub[repeated].Sub[0]
	if each.Op != syntax.OpCharClass {
		return p
	}

	first, ok := asciiTable(tree.Sub[class].Rune)
	rest, ok2 := asciiTable(each.Rune)

	if ok && ok2 {
		p.first, p.rest = first, rest
	}

	return p
}

// rangeEnds is how many runes a range of a character class takes: its first and its last.
const rangeEnds = 2

// asciiTable turns the ranges of a character class into a table. It reports false when the
// class holds a character outside ASCII.
func asciiTable(ranges []rune) (*[utf8.RuneSelf]bool, bool) {
	table := new([utf8.RuneSelf]bool)

	for i := 0; i+1 < len(ranges); i += rangeEnds {
		if ranges[i+1] >= utf8.RuneSelf {
			return nil, false
		}

		for c := ranges[i]; c <= ranges[i+1]; c++ {
			table[c] = true
		}
	}

	return table, true
}

func (p *namePattern) match(name string) bool {
	if p.first == nil {
		return p.re.MatchString(name)
	}

	if name == "" || name[0] >= utf8.RuneSelf || !p.first[name[0]] {
		return false
	}

	for i := 1; i < len(name); i++ {
		if c := name[i]; c >= utf8.RuneSelf || !p.rest[c] {
			return false
		}
	}

	return true
}
