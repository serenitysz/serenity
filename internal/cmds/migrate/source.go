package migrate

import (
	"bytes"
	"cmp"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/writefile"
)

// maxLineLength is the rule that also finds what a comment itself makes too long.
const maxLineLength = "max-line-length"

// source is a Go file with comments that hide issues from another linter.
type source struct {
	src     []byte
	tree    *ast.File
	tokens  *token.File
	eol     string
	longest int // that a line can be, or 0
	wide    int // how many characters a tab counts as
	limit   int // of the lines with a comment of ours, when there is another place for it

	issues   []issue
	comments []*comment
	enables  []*comment // each //revive:enable
	edits    []*rules.Edit
	changed  int      // how many of comments
	after    [][]byte // the lines once the edits are in the file
}

// issue is one that Serenity finds.
type issue struct {
	rule  string
	line  int
	limit int      // of the length of the line
	by    *comment // the last one that hides it from the other linter, or nil
}

// comment is one that hides issues from another linter. It goes up to the end of its line.
type comment struct {
	text        string
	start, end  int // its offsets
	line        int
	first, last int // the lines of its group
	parts       []*part
	list        string // the names of the parts, or "" when it is for all rules
	reason      string
	region      bool     // it goes on up to another comment, or to the end of the file
	rules       []string // the ones here for what it hides
	limit       int      // of the length of its line, when it hides that the line is longer
}

// part is what a comment says about one name.
type part struct {
	name     string // as the comment has it
	key      string // of names.rules
	from, to int    // the lines that it is for
	hits     []*issue
	all      bool     // it is one of a comment for all rules
	end      *comment // the //revive:enable that ends it
	done     bool     // Serenity has its own comment for it
	rules    []string
}

func (p *part) hides(it *issue, n names) bool {
	return p.from <= it.line && it.line <= p.to && slices.Contains(n.rules[p.key], it.rule)
}

func newSource(file linter.Source, issues []issue, longest, wide int) *source {
	fset := token.NewFileSet()

	tree, err := parser.ParseFile(fset, file.Path, file.Data, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return &source{tree: &ast.File{}} // the check says so, and finds nothing else in it
	}

	s := &source{
		src: file.Data, tree: tree, tokens: fset.File(tree.Package), eol: "\n", issues: issues,
		longest: longest, wide: wide, limit: min(cmp.Or(longest, lllMaxLineLength), lllMaxLineLength),
	}

	if bytes.Contains(s.src, []byte("\r\n")) {
		s.eol = "\r\n"
	}

	return s
}

// nodesAt calls a function with the nodes that an offset is in, and with others around it, from the
// longest one on.
func (s *source) nodesAt(offset int, visit func(n ast.Node, at token.Pos)) {
	at := s.tokens.Pos(offset)
	next, _ := slices.BinarySearchFunc(s.tree.Decls, at+1, func(decl ast.Decl, end token.Pos) int {
		return cmp.Compare(decl.End(), end)
	})

	near := *s.tree // the comment after a declaration is one of its nodes, so the one before counts too
	near.Decls = near.Decls[max(next-1, 0):min(next+1, len(near.Decls))]

	ast.Inspect(&near, func(n ast.Node) bool {
		switch n.(type) {
		case nil:
			return false
		case *ast.File:
			n = s.tree
		case *ast.DeclStmt: // it can have comments that are not between its start and its end
		case ast.Stmt, ast.Expr:
			if at < n.Pos() || n.End() <= at {
				return false
			}
		}

		visit(n, at)

		return true
	})
}

// endOf returns the last line of the longest node that starts at an offset, or 0 when none does.
func (s *source) endOf(offset int) (last int) {
	s.nodesAt(offset, func(n ast.Node, at token.Pos) {
		if n.Pos() == at {
			last = max(last, s.line(n.End()))
		}
	})

	return last
}

// isInside reports whether a line starts in the middle of a string or of a comment.
func (s *source) isInside(line int) (is bool) {
	s.nodesAt(s.start(line), func(n ast.Node, at token.Pos) {
		if _, ok := n.(*ast.BasicLit); ok && n.Pos() < at {
			is = true
		}
	})

	at := s.tokens.LineStart(line)
	has := func(c *ast.CommentGroup) bool { return c.Pos() < at && at < c.End() }

	return is || slices.ContainsFunc(s.tree.Comments, has)
}

func (s *source) line(pos token.Pos) int { return s.tokens.PositionFor(pos, false).Line }

// start returns the offset of a line, and code that of what comes after its indentation.
func (s *source) start(line int) int { return s.tokens.Offset(s.tokens.LineStart(line)) }

func (s *source) code(line int) int {
	return len(s.src) - len(bytes.TrimLeft(s.src[s.start(line):], " \t"))
}

// lastOf returns the last line of the code that starts a line, or 0 when nothing does.
func (s *source) lastOf(line int) int {
	if line > s.tokens.LineCount() {
		return 0
	}

	at := s.code(line)
	if at == len(s.src) || s.src[at] == '\r' || s.src[at] == '\n' {
		return 0
	}

	return max(line, s.endOf(at))
}

// The groups of the expressions below.
const (
	nolintNames, nolintReason                          = 1, 2
	reviveVerb, reviveScope, reviveNames, reviveReason = 1, 2, 3, 4
)

// The comments that hide issues from golangci-lint and from Revive.
var (
	nolintComment = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`^//[/ ]*nolint(?: |$|:([^/]+))(.*)$`)
	})
	reviveComment = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`^//\s*revive:(enable|disable)(?:-(line|next-line))?(?::(\S+))?\s*(?: (.+))?$`)
	})
)

// find looks for the comments that hide issues, and for which of those of Serenity.
func (s *source) find(n names) {
	open := map[string]*part{} // the parts of a //revive:disable that nothing ended so far

	for _, group := range s.tree.Comments {
		first := true

		for _, node := range group.List {
			if node.Text[1] == '*' || !strings.Contains(node.Text, "nolint") && !strings.Contains(node.Text, "revive:") {
				continue
			}

			c := &comment{
				start: s.tokens.Offset(node.Pos()), line: s.line(node.Pos()),
				first: s.line(group.Pos()), last: s.line(group.End()),
			}
			text, _, _ := bytes.Cut(s.src[c.start:], []byte("\n"))
			c.text = string(bytes.TrimRight(text, "\r"))
			c.end = c.start + len(c.text)

			if match := nolintComment().FindStringSubmatch(c.text); match != nil {
				to := c.last
				if first {
					to = max(to, s.below(group, c.last+1))
				}

				s.nolint(c, match, to)

				first = false
			} else if match := reviveComment().FindStringSubmatch(c.text); match != nil {
				s.revive(c, match, open, n)
			}
		}
	}

	for i := range s.issues {
		it := &s.issues[i]

		for _, c := range s.comments {
			if slices.ContainsFunc(c.parts, func(p *part) bool { return p.hides(it, n) }) {
				it.by = c
			}
		}

		if it.by == nil {
			continue
		}

		for _, p := range it.by.parts {
			if p.hides(it, n) {
				p.hits = append(p.hits, it)
			}
		}
	}
}

// below returns the last line of what starts in a line in the same column as a group of comments, or 0.
// golangci-lint takes the first comment of the group for that too.
func (s *source) below(group *ast.CommentGroup, line int) int {
	if line > s.tokens.LineCount() {
		return 0
	}

	at := s.start(line) + s.tokens.PositionFor(group.Pos(), false).Column - 1
	if s.line(s.tokens.Pos(at)) != line {
		return 0
	}

	return s.endOf(at)
}

// nolint adds a comment of golangci-lint, by what the expression found. to is the last line it is for.
func (s *source) nolint(c *comment, match []string, to int) {
	s.comments = append(s.comments, c)
	c.list, c.reason = match[nolintNames], match[nolintReason]

	for name := range strings.SplitSeq(c.list, ",") {
		switch key := strings.ToLower(strings.TrimSpace(name)); key {
		case "":
		case "all":
			c.list = ""
		default:
			c.parts = append(c.parts, &part{name: name, key: "nolint:" + key, from: c.first, to: to})
		}
	}

	if c.list == "" {
		c.parts = []*part{{key: "nolint:", from: c.first, to: to, all: true}}
	}
}

// revive adds a comment of Revive, by what the expression found. open has the parts that it can end.
func (s *source) revive(c *comment, match []string, open map[string]*part, n names) {
	enable, scope := match[reviveVerb] == "enable", match[reviveScope]
	c.list, c.reason, c.region = match[reviveNames], match[reviveReason], scope == ""

	if enable {
		s.enables = append(s.enables, c)
	} else {
		s.comments = append(s.comments, c)
	}

	list := strings.Split(c.list, ",")

	if c.list == "" {
		all := maps.Keys(n.rules)
		if enable {
			all = maps.Keys(open)
		}

		list = nil

		for _, key := range slices.Sorted(all) {
			if name, ok := strings.CutPrefix(key, "revive:"); ok {
				list = append(list, name)
			}
		}
	}

	for _, name := range list {
		p := &part{name: name, key: "revive:" + name, from: c.last, to: c.last, all: c.list == ""}
		before := open[p.key]

		switch {
		case enable && c.region && before != nil:
			p = before
			p.to, p.end = c.last, c
			delete(open, p.key)
		case enable || before != nil:
			p.to = 0 // it changes nothing
		case c.region:
			p.to = s.tokens.LineCount()
			open[p.key] = p
		case scope == "next-line":
			p.from++
			p.to++
		}

		c.parts = append(c.parts, p)
	}
}

// left reports whether a comment stays as it is for a rule that is here, and returns what Serenity
// finds there.
func (c *comment) left(n names) (found []string, is bool) {
	for _, p := range c.parts {
		if p.done {
			continue
		}

		for _, it := range p.hits {
			found = append(found, it.rule)
		}

		is = is || len(p.hits) > 0 || n.only[p.key] && !p.all
	}

	slices.Sort(found)

	return slices.Compact(found), is
}

// rest returns what stays of a comment, or "" when nothing does.
func (c *comment) rest() string {
	var kept []string

	for _, p := range c.parts {
		if !p.done || p.all {
			kept = append(kept, p.name)
		}
	}

	switch {
	case len(kept) == 0:
		return ""
	case c.list == "":
		return c.text
	}

	after := c.list[len(strings.TrimRight(c.list, " ")):]
	names := strings.TrimSpace(strings.Join(kept, ","))

	if c.list[0] == ' ' {
		names = " " + names
	}

	return strings.Replace(c.text, ":"+c.list, ":"+names+after, 1)
}

// replace makes the edits for the comments that hide what Serenity finds.
func (s *source) replace() {
	for _, c := range s.comments {
		if s.swap(c) {
			s.changed++
		}
	}

	for _, c := range s.enables {
		for _, p := range c.parts {
			c.rules = append(c.rules, p.rules...)
		}

		if len(c.rules) > 0 {
			s.put(c, "-end", c.rest())
		}
	}
}

// swap makes the edits for a comment, and reports whether there are any.
func (s *source) swap(c *comment) bool {
	parts := slices.DeleteFunc(slices.Clone(c.parts), func(p *part) bool { return len(p.hits) == 0 })

	ended := slices.ContainsFunc(parts, func(p *part) bool { return p.end != nil })
	if ended { // one comment cannot also be for what goes up to the end of the file
		parts = slices.DeleteFunc(parts, func(p *part) bool { return p.end == nil })
	}

	if len(parts) == 0 {
		return false
	}

	for _, p := range parts {
		p.done = true
	}

	rest := c.rest()

	for _, p := range parts {
		for _, it := range p.hits {
			if it.rule == maxLineLength && it.line == c.line {
				if s.width(s.with(c, rest)) <= it.limit {
					continue // only the comment makes the line too long
				}

				c.limit = it.limit
			}

			p.rules = append(p.rules, it.rule)
		}

		c.rules = append(c.rules, p.rules...)
	}

	placed := s.place(c, rest, ended)
	if !placed {
		for _, p := range parts {
			p.done, p.rules = false, nil
		}
	}

	return placed
}

// with returns the line of a comment with something else in its place.
func (s *source) with(c *comment, text string) string {
	return strings.TrimRight(string(s.src[s.start(c.line):c.start])+text, " \t")
}

// width returns how many characters a line counts as.
func (s *source) width(line string) int {
	return utf8.RuneCountInString(line) + (s.wide-1)*strings.Count(line, "\t")
}

// padding finds the spaces that line up some code with that of other lines, and strings, which have
// spaces of their own.
var padding = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|` + "`[^`]*`" + `)|( ) +`)
})

// place finds where a comment of ours hides the same, and reports whether it can be anywhere.
func (s *source) place(c *comment, rest string, ended bool) bool {
	header := s.line(s.tree.Package)

	switch own := s.own(c); {
	case len(c.rules) == 0:
		s.cut(c, rest)
	case ended:
		for _, p := range c.parts {
			if p.done && !s.same([]*part{p}, c.first, p.end.line) {
				return false
			}
		}

		s.put(c, "-start", rest)
	case c.region || own && c.last+1 == header:
		if !s.same(c.parts, 1, s.tokens.LineCount()) {
			return false
		}

		if c.line < header {
			s.put(c, "-file", rest)
			break
		}

		at := s.tokens.Offset(s.tree.Package)
		if s.tree.Doc != nil {
			at = s.tokens.Offset(s.tree.Doc.Pos())
		}

		s.edit(at, at, s.ours(c, "-file")+s.eol+s.eol)
		s.cut(c, rest)
	case own:
		return s.placeAbove(c, rest)
	default:
		return s.placeAtEnd(c, rest)
	}

	return true
}

// placeAbove replaces a comment that has a line of its own, and so is for its group and the code below that.
func (s *source) placeAbove(c *comment, rest string) bool {
	is := s.same(c.parts, c.first, s.lastOf(c.last+1))
	if is {
		s.put(c, "", rest)
	}

	return is
}

// placeAtEnd replaces a comment at the end of a line with code. If something stays there or the line would
// be too long, ours goes above it, unless that would hide more.
func (s *source) placeAtEnd(c *comment, rest string) bool {
	if !s.same(c.parts, c.line, c.line) {
		return false
	}

	last, size := s.lastOf(c.line), s.width(s.with(c, strings.TrimSpace(rest+" "+s.ours(c, ""))))

	// A comment above a line also ends the lines that gofmt lines up, so this one can become shorter.
	long := c.limit > 0 && (last > c.line || s.width(padding().ReplaceAllString(s.with(c, rest), "$1$2")) <= c.limit)

	switch {
	case rest == "" && size <= s.limit, long:
		s.put(c, "", rest)
	case !s.isInside(c.line) && s.same(c.parts, s.above(c.line), last):
		at := s.code(c.line)
		s.edit(at, at, s.ours(c, "")+s.eol+s.indent(c.line))
		s.cut(c, rest)
	case s.longest > 0 && size > s.longest && s.width(s.with(c, c.text)) <= s.longest:
		return false // ours would make the line too long
	default:
		s.put(c, "", rest)
	}

	return true
}

// same reports whether some lines have all that the parts of a comment hide, and nothing for their rules
// that the other linter shows.
func (s *source) same(parts []*part, from, to int) bool {
	for _, p := range parts {
		for i := range s.issues {
			it := &s.issues[i]
			covered := from <= it.line && it.line <= to
			wrong := covered && it.by == nil || !covered && slices.Contains(p.hits, it)

			if wrong && slices.Contains(p.rules, it.rule) {
				return false
			}
		}
	}

	return true
}

// above returns the first line of the comments right above a line, or the line itself without any. A comment of ours
// there is one of them.
func (s *source) above(line int) int {
	for _, group := range s.tree.Comments {
		first := s.line(group.Pos())
		if s.line(group.End()) == line-1 && s.code(first) == s.tokens.Offset(group.Pos()) {
			return first
		}
	}

	return line
}

// own reports whether a comment has a line of its own.
func (s *source) own(c *comment) bool { return s.code(c.line) == c.start }

func (s *source) indent(line int) string { return string(s.src[s.start(line):s.code(line)]) }

// ours returns the comment of Serenity that replaces another one.
func (s *source) ours(c *comment, suffix string) string {
	slices.Sort(c.rules)
	c.rules = slices.Compact(c.rules)

	text := rules.IgnoreDirective + suffix + " " + strings.Join(c.rules, ", ")
	if suffix == "-end" {
		return text
	}

	from := golangci
	if strings.HasPrefix(c.parts[0].key, "revive:") {
		from = revive
	}

	return text + ": " + cmp.Or(strings.TrimSpace(strings.TrimLeft(c.reason, "/ ")), "migrated from "+from)
}

// put writes ours where a comment is, with the rest of that one.
func (s *source) put(c *comment, suffix, rest string) {
	text := s.ours(c, suffix)

	if !s.own(c) {
		s.edit(c.start, c.end, strings.TrimSpace(rest+" "+text))
		return
	}

	if rest != "" {
		text += s.eol + s.indent(c.line) + rest
	}

	s.edit(c.start, c.end, text)
}

// cut leaves the rest of a comment, or nothing of its line if that is all it has.
func (s *source) cut(c *comment, rest string) {
	start, end := c.start, c.end

	switch {
	case rest != "":
	case !s.own(c):
		start = len(bytes.TrimRight(s.src[:start], " \t"))
	case c.line < s.tokens.LineCount():
		start, end = s.start(c.line), s.start(c.line+1)
	}

	s.edit(start, end, rest)
}

func (s *source) edit(start, end int, text string) {
	s.edits = append(s.edits, &rules.Edit{Text: text, Start: uint32(start), End: uint32(end)})
}

// lineAfter returns the line of a comment that stays once the edits are in the file. As gofmt can move one of ours,
// it is the closest line with the comment to where the edits leave it.
func (s *source) lineAfter(c *comment) int {
	line := c.line

	for _, edit := range s.edits {
		if int(edit.Start) <= c.start {
			line += strings.Count(edit.Text, "\n") - bytes.Count(s.src[edit.Start:edit.End], []byte("\n"))
		}
	}

	text := []byte(c.rest())
	has := func(line int) bool { return 0 < line && line <= len(s.after) && bytes.Contains(s.after[line-1], text) }

	for away := range s.after {
		switch {
		case has(line + away):
			return line + away
		case has(line - away):
			return line - away
		}
	}

	return line
}

// write puts the edits in the file.
func (s *source) write(l *linter.Linter, path string) error {
	slices.SortStableFunc(s.edits, func(a, b *rules.Edit) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.End, b.End))
	})

	text, err := l.Format(path, s.src, rules.ApplyEdits(s.src, s.edits))
	if err != nil {
		return err //serenity:ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	if err := writefile.Replace(path, s.src, text); err != nil {
		return exception.CommandError("could not write %q: %w", path, errors.Unwrap(err))
	}

	s.after = bytes.Split(text, []byte("\n"))

	return nil
}
