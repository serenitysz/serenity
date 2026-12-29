package rules

import (
	"errors"
	"fmt"
	"iter"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// RelPath is how a file is matched against globs: its path relative to root with forward slashes,
// or its absolute path when it lies outside root.
func RelPath(root, file string) string {
	if root != "" {
		rel, err := filepath.Rel(root, file)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel)
		}
	}

	return filepath.ToSlash(file)
}

// Glob is a pattern of the config that matches files, as one folder sees it: what the names on the way from
// there to a file have to match, with ** standing for any number of folders, and whether the last one has to be
// that of a folder. Without segments, it matches all that is in the folder.
type Glob struct {
	segments []string
	dirOnly  bool
	// Of is the place of what it is about in its list of the config.
	Of int
}

// CompileGlob reads a pattern as .gitignore does. A pattern with a slash at its start or in
// its middle is anchored at the config folder; one without matches a name at any depth. A
// leading ./ is the same anchor, and a trailing / matches only directories. A pattern that
// matches a directory covers everything below it. *, ? and [...] work as in path.Match within
// one segment, and [!...] is [^...].
func CompileGlob(pattern string) Glob {
	p := strings.ReplaceAll(strings.TrimPrefix(pattern, "./"), "[!", "[^")
	dirOnly := strings.HasSuffix(p, "/")
	p = strings.TrimSuffix(p, "/")

	if !strings.Contains(p, "/") {
		p = "**/" + p
	}

	segments := strings.Split(strings.TrimPrefix(p, "/"), "/")
	segments = slices.CompactFunc(segments, func(a, b string) bool { return a == "**" && b == "**" })

	return Glob{segments: rest(segments), dirOnly: dirOnly}
}

// rest returns the segments that are left to match, or none when they match anything.
func rest(segments []string) []string {
	if len(segments) == 1 && segments[0] == "**" {
		return nil
	}

	return segments
}

// String returns a pattern that compiles to g.
func (g Glob) String() string {
	if len(g.segments) == 0 {
		return "**"
	}

	text := strings.Join(g.segments, "/")
	if name, ok := strings.CutPrefix(text, "**/"); !strings.Contains(name, "/") {
		text = name // one name is for any folder

		if !ok {
			text = "/" + name
		}
	}

	if g.dirOnly {
		text += "/"
	}

	return text
}

// heeds reports whether g is another pattern in the folder with a name than in the one around it.
func (g Glob) heeds(name string) bool {
	return len(g.segments) > 0 && (g.segments[0] != "**" || matches(g.segments[1], name))
}

// Under returns the pattern that matches from a folder above what g matches from the one that the names lead to.
// One for any folder is the same there, unless a name on the way matters to it.
func (g Glob) Under(folder []string) Glob {
	if !slices.ContainsFunc(folder, g.heeds) {
		return g
	}

	segments := make([]string, 0, len(folder)+len(g.segments))
	for _, name := range folder {
		segments = append(segments, literal.Replace(name))
	}

	g.segments = append(segments, g.segments...)

	return g
}

// literal makes a segment that only matches a name.
var literal = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`)

// Anywhere returns the pattern that matches in any folder what g matches in that of the config, or false when g
// does so already.
func (g Glob) Anywhere() (Glob, bool) {
	if len(g.segments) == 0 || g.segments[0] == "**" {
		return g, false
	}

	g.segments = append([]string{"**"}, g.segments...)

	return g, true
}

// Match reports whether the glob matches a file, given by the names on the way to it.
func (g Glob) Match(file []string) bool {
	here, last := Globs{g}, len(file)-1
	for range here.Enter(file[:last]...).Matching(file[last]) {
		return true
	}

	return false
}

// Globs are patterns as one folder sees them. They move along with a walk, so nothing looks at a whole path: most
// folders change none of them, and those about other folders are gone after a few names.
type Globs []Glob

// Add appends patterns about an entry of a list of the config.
func (gs Globs) Add(of int, patterns ...string) Globs {
	for _, pattern := range patterns {
		g := CompileGlob(pattern)
		g.Of = of
		gs = append(gs, g)
	}

	return gs
}

// Enter returns the patterns as a folder below sees them, given by the names on the way to it.
func (gs Globs) Enter(folder ...string) Globs {
	for _, name := range folder {
		i := slices.IndexFunc(gs, func(g Glob) bool { return g.heeds(name) })
		if i < 0 {
			continue
		}

		inside := append(Globs(nil), gs[:i]...)
		for _, g := range gs[i:] {
			inside = g.enter(name, inside)
		}

		gs = inside
	}

	return gs
}

// enter appends what is left of g in the folder with a name.
func (g Glob) enter(name string, inside Globs) Globs {
	if !g.heeds(name) {
		return append(inside, g)
	}

	if g.segments[0] == "**" { // it can also take the name, or end before it
		inside = append(inside, g)
		g.segments = g.segments[1:]
	}

	if matches(g.segments[0], name) {
		g.segments = rest(g.segments[1:])
		inside = append(inside, g)
	}

	return inside
}

// Cover reports whether one of the patterns matches all that is in the folder.
func (gs Globs) Cover() bool {
	return slices.ContainsFunc(gs, func(g Glob) bool { return len(g.segments) == 0 })
}

// Matching yields what the patterns that match a file of the folder are about, in order and once.
func (gs Globs) Matching(name string) iter.Seq[int] {
	return func(yield func(int) bool) {
		last := -1

		for _, g := range gs {
			if g.Of != last && g.matches(name) {
				if last = g.Of; !yield(last) {
					return
				}
			}
		}
	}
}

func (g Glob) matches(name string) bool {
	if len(g.segments) > 1 && g.segments[0] == "**" {
		g.segments = g.segments[1:]
	}

	return len(g.segments) == 0 || len(g.segments) == 1 && !g.dirOnly && matches(g.segments[0], name)
}

// matches reports whether a segment matches a name.
func matches(segment, name string) bool {
	ok, _ := path.Match(segment, name)
	return ok
}

// ValidateGlob reports a pattern that can never match: malformed, empty, or with a
// segment that is empty, . or .., since globs cannot leave the config folder. The ! and {a,b} of
// other tools have no meaning here, so they would only match a file with that name.
func ValidateGlob(pattern string) error {
	if pattern == "" {
		return errors.New("a glob is empty")
	}

	if pattern[0] == '!' {
		return fmt.Errorf("glob %q can match no file: ! does not bring files back, so name only those to match", pattern)
	}

	if all := spell(pattern); len(all) > 1 {
		return fmt.Errorf(`glob %q can match no file: write "%s" instead`, pattern, strings.Join(all, `", "`))
	}

	for _, segment := range CompileGlob(pattern).segments {
		switch segment {
		case "", ".", "..":
			return fmt.Errorf("glob %q can match no file: it is relative to the config folder", pattern)
		}

		if _, err := path.Match(segment, ""); err != nil {
			return fmt.Errorf("glob %q is malformed: %w", pattern, err)
		}
	}

	return nil
}

// spell returns the patterns that one with {a,b} stands for in other tools, or the first ones of very many.
func spell(pattern string) (all []string) {
	const enough = 50

	end := strings.IndexByte(pattern, '}')
	start := strings.LastIndexByte(pattern[:max(end, 0)], '{')

	if start < 0 {
		return []string{pattern}
	}

	for text := range strings.SplitSeq(pattern[start+1:end], ",") {
		if all = append(all, spell(pattern[:start]+text+pattern[end+1:])...); len(all) >= enough {
			break
		}
	}

	return all
}
