package migrate

import (
	"path"
	"path/filepath"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/rules"
)

const (
	// maxSpellings is how many texts a regular expression can stand for to become patterns.
	maxSpellings = 32
	// maxClass is how many characters of a class can be spelled out.
	maxClass = 4
	// ends are the runes that regexp/syntax has for each range of a class: the first and the last.
	ends = 2
)

// filter is what the other linter has to tell the files that something is for.
type filter struct {
	text string // as its config has it
	re   *regexp.Regexp
	// absolute is set when it is about the whole path of a file, of which only what is below the folder
	// of the other linter counts. folder is set when it is about the path of the folder of a file.
	absolute, folder bool
	// globs are the patterns that match the same files. plan.place looks for them.
	globs  []string
	placed bool
}

// project has the Go files of the folder that the new config is for.
type project struct {
	segments [][]string // of the path of each file in that folder
	// there has the paths of the same files from the folder that the other linter takes them from, and
	// here makes what starts in that folder start in the one of the project.
	there []string
	here  *strings.Replacer

	sets map[string]fileSet // of the patterns seen so far
}

// newProject returns the files of root. base is the folder that the other linter takes them from.
func newProject(root, base string) *project {
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}

	if abs, err := filepath.Abs(base); err == nil {
		base = abs
	}

	above, inside := below(base, root), below(root, base)
	p := &project{
		here: strings.NewReplacer(begin+anything, anything, begin+"/"+above, begin+"/"+inside, begin+above, begin+inside),
		sets: map[string]fileSet{},
	}

	for _, file := range linter.GoFiles(root) {
		p.segments = append(p.segments, strings.Split(rules.RelPath(root, file), "/"))

		if there, err := filepath.Rel(base, file); err == nil {
			file = there
		}

		p.there = append(p.there, filepath.ToSlash(file))
	}

	return p
}

// below returns the path of a folder below another one, with a slash at its end, or "" when it is not
// below it.
func below(dir, folder string) string {
	if rel := rules.RelPath(dir, folder); rel != "." && !path.IsAbs(rel) && filepath.IsLocal(rel) {
		return rel + "/"
	}

	return ""
}

// fileSet has a file of the project at each index that is true.
type fileSet []bool

func (s fileSet) within(other fileSet) bool {
	for i, in := range s {
		if in && !other[i] {
			return false
		}
	}

	return true
}

func (s fileSet) meets(other fileSet) bool {
	for i, in := range s {
		if in && other[i] {
			return true
		}
	}

	return false
}

func (p *project) set(has func(i int) bool) fileSet {
	set := make(fileSet, len(p.there))
	for i := range set {
		set[i] = has(i)
	}

	return set
}

// matched returns the files of a filter. re is its expression, or a part of it.
func (p *project) matched(f *filter, re *regexp.Regexp) fileSet {
	return p.set(func(i int) bool {
		switch name := p.there[i]; {
		case f.absolute:
			return re.MatchString("/" + name)
		case f.folder:
			return re.MatchString(path.Dir(name))
		default:
			return re.MatchString(name)
		}
	})
}

// of returns the files that a pattern of a config here matches.
func (p *project) of(glob string) fileSet {
	if p.sets[glob] == nil {
		compiled := rules.CompileGlob(glob)
		p.sets[glob] = p.set(func(i int) bool { return compiled.Match(p.segments[i]) })
	}

	return p.sets[glob]
}

// globs returns the patterns of a config that match the same files as f does, which are in all, or nil
// when there are none. An expression says less than people think: test/ is also in latest/. The files
// of the project tell which of the patterns that it could be are right.
func (p *project) globs(f *filter, all fileSet) []string {
	tree, err := syntax.Parse(f.re.String(), syntax.Perl)
	if err != nil {
		return nil
	}

	texts, some := spell(tree), all

	var globs []string

	for _, text := range texts {
		if len(texts) > 1 {
			some = p.matched(f, regexp.MustCompile(expression.Replace(regexp.QuoteMeta(text))))
		}

		could := patterns(p.here.Replace(text), f)

		i := slices.IndexFunc(could, func(glob string) bool {
			return rules.ValidateGlob(glob) == nil && some.within(p.of(glob)) && p.of(glob).within(all)
		})

		switch {
		case i >= 0:
			globs = append(globs, could[i])
		case slices.Contains(some, true):
			return nil
		}
	}

	if !all.within(p.set(func(i int) bool {
		return slices.ContainsFunc(globs, func(glob string) bool { return p.of(glob)[i] })
	})) {
		return nil // no spelling has all of what an expression matches, such as (?i)test
	}

	return needed(globs)
}

// needed returns the patterns once, and without those that one of the others has too: mocks/ also is
// /mocks/.
func needed(globs []string) (all []string) {
	for _, glob := range globs {
		name, anchored := strings.CutPrefix(glob, "/")
		if !slices.Contains(all, glob) && !(anchored && slices.Contains(globs, name)) {
			all = append(all, glob)
		}
	}

	return all
}

// What a spelling has where the expression is not about a certain text.
const (
	begin    = "\x01"
	end      = "\x02"
	anything = "\x03"
	inName   = "\x04" // anything but a slash
	one      = "\x05" // any character
)

// expression turns a spelling whose text is quoted back into an expression.
var expression = strings.NewReplacer(begin, "^", end, "$", anything, ".*", inName, "[^/]*", one, ".")

// spell returns the texts that a regular expression stands for, or nil when there are too many or it
// has something that no pattern does.
func spell(re *syntax.Regexp) []string {
	switch re.Op {
	case syntax.OpEmptyMatch:
		return []string{""}
	case syntax.OpLiteral:
		return []string{string(re.Rune)}
	case syntax.OpBeginText, syntax.OpBeginLine:
		return []string{begin}
	case syntax.OpEndText, syntax.OpEndLine:
		return []string{end}
	case syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return []string{one}
	case syntax.OpCharClass:
		return spellClass(re.Rune)
	case syntax.OpCapture:
		return spell(re.Sub[0])
	case syntax.OpQuest:
		return join(re.Sub, func(all, sub []string) []string { return append(append(all, ""), sub...) })
	case syntax.OpAlternate:
		return join(re.Sub, func(all, sub []string) []string { return append(all, sub...) })
	case syntax.OpConcat:
		return join(re.Sub, func(all, sub []string) []string {
			if all == nil {
				return sub
			}

			var product []string

			for _, start := range all {
				for _, rest := range sub {
					product = append(product, start+rest)
				}
			}

			return product
		})
	case syntax.OpStar, syntax.OpPlus:
		return spellRepeated(re.Sub[0])
	default:
		return nil
	}
}

// join returns the spellings of several expressions, or nil when one of them has none.
func join(subs []*syntax.Regexp, add func(all, sub []string) []string) (all []string) {
	for _, sub := range subs {
		texts := spell(sub)
		if texts == nil {
			return nil
		}

		if all = add(all, texts); len(all) > maxSpellings {
			return nil
		}
	}

	return all
}

// spellClass returns the characters of a class.
func spellClass(class []rune) (all []string) {
	for from := range slices.Chunk(class, ends) {
		for r := from[0]; r <= from[1]; r++ {
			if len(all) == maxClass {
				return []string{one}
			}

			if r != '\\' { // it is in classes for the paths of Windows
				all = append(all, string(r))
			}
		}
	}

	return all
}

func spellRepeated(re *syntax.Regexp) []string {
	switch re.Op {
	case syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return []string{anything}
	case syntax.OpCapture:
		return spellRepeated(re.Sub[0])
	case syntax.OpCharClass:
		for from := range slices.Chunk(re.Rune, ends) {
			if from[0] <= '/' && '/' <= from[1] {
				return []string{anything}
			}
		}

		return []string{inName}
	default:
		return nil
	}
}

// patterns returns what a spelling could be in a config here, the simplest first.
func patterns(text string, f *filter) (all []string) {
	text, rooted := strings.CutPrefix(text, begin)
	text, whole := strings.CutSuffix(text, end)

	if rest := strings.TrimLeft(text, anything); rest != text {
		text, rooted = rest, false
	}

	if rest := strings.TrimSuffix(text, anything+".go"); whole && rest != text {
		text, whole = rest, false
	}

	if rest := strings.TrimRight(text, anything); rest != text {
		text, whole = rest, false
	}

	if text == "" {
		return []string{"*.go"}
	}

	text = strings.NewReplacer(
		"/"+anything+"/", "/**/", "/"+anything, "/**/*", anything+"/", "*/**/", anything, "*", inName, "*", one, ".",
	).Replace(text)

	for _, start := range starts(text, rooted, f.absolute) {
		if f.folder {
			start = strings.TrimSuffix(start, "/") + "/"
		}

		all = append(all, start)

		if !whole && !strings.HasSuffix(start, "/") {
			all = append(all, start+"*")
		} else if !whole && f.folder && !strings.HasSuffix(text, "/") {
			all = append(all, strings.TrimSuffix(start, "/")+"*/")
		}
	}

	return all
}

// starts returns what a text could be with regard to where it starts in a path.
func starts(text string, rooted, absolute bool) []string {
	rest, slash := strings.CutPrefix(text, "/")
	nested := strings.Contains(strings.TrimSuffix(rest, "/"), "/")

	switch {
	case rooted && slash != absolute:
		return nil // it matches nothing
	case rooted && nested:
		return []string{rest}
	case rooted:
		return []string{"/" + rest}
	case slash && nested:
		return []string{"**/" + rest, "*/**/" + rest}
	case slash:
		return []string{rest, "*/**/" + rest}
	case nested:
		return []string{text, "**/" + text, "**/*" + text}
	case strings.ContainsAny(text[:1], "._-"):
		return []string{"*" + text} // it is the end of a name
	default:
		return []string{text, "*" + text}
	}
}

// globExpr returns the regular expression for a glob in which only ** goes over slashes. Without what
// a ** at an end stands for it matches the same, and much faster.
func globExpr(glob string) string {
	return strings.TrimSuffix(strings.TrimPrefix("^"+globParts.Replace(glob)+"$", "^.*"), ".*$")
}

var globParts = strings.NewReplacer(
	"**", ".*", "*", "[^/]*", "?", "[^/]", "{", "(?:", ",", "|", "}", ")", "[!", "[^",
	".", `\.`, "+", `\+`, "(", `\(`, ")", `\)`, "|", `\|`, "^", `\^`, "$", `\$`,
)
