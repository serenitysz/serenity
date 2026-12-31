package rules

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"slices"
	"strings"
	"sync"

	"github.com/serenitysz/serenity/internal/suggest"
	"github.com/serenitysz/serenity/internal/version"
)

// IgnoreDirective starts a suppression comment. As a directive of Go, the comment is not in the docs of the package.
const IgnoreDirective = directivePrefix + ignore

const (
	toolName        = "serenity"
	directivePrefix = "//" + toolName + ":"
)

// The names of the directives.
const (
	ignore      = "ignore"
	ignoreFile  = "ignore-file"
	ignoreStart = "ignore-start"
	ignoreEnd   = "ignore-end"
)

var directiveNames = []string{ignore, ignoreFile, ignoreStart, ignoreEnd}

// untilWord comes before the last day of a suppression, after the names of the rules.
const untilWord = "until"

// blanks are those that a line can have.
const blanks = " \t\r"

// SuppressionScope is what a suppression covers.
type SuppressionScope uint8

const (
	// ScopeLine is the line the comment is on, after or before code.
	ScopeLine SuppressionScope = iota
	// ScopeBlock is the declaration, statement or element below the comment, all of it.
	ScopeBlock
	// ScopeRange is from a start comment to its end comment.
	ScopeRange
	// ScopeFile is the whole file.
	ScopeFile
)

func (s SuppressionScope) String() string {
	return [...]string{ScopeLine: "line", ScopeBlock: "block", ScopeRange: "range", ScopeFile: "file"}[s]
}

// Suppression is one rule that a comment turns off. A comment that lists several rules gives as
// many, one after the other.
type Suppression struct {
	place

	Rule   string
	Reason string
	// Until is the last day that it is for, or 0 when it has none.
	Until Day
	Scope SuppressionScope
	// From and To are the first and the last line it covers.
	From, To int

	name   string // of the directive
	idle   string // what is wrong when it covers none, or "" for the usual message
	id     uint16
	hides  Severity // that of the issues that it covered, when there is one
	open   bool     // a range that no end has closed yet
	used   bool     // it covered an issue
	repeat bool     // not the first of its comment
}

// Suppressions are those of one file, and what is wrong with their comments. Nil is a file
// without any.
type Suppressions struct {
	List []Suppression
	// Hidden is how many issues Apply dropped, and Days are those on which it gives the same.
	Hidden int
	Days   Days

	problems []Issue
}

// Covers reports whether a suppression covers an issue of the rule id on line.
func (s *Suppressions) Covers(id uint16, line int) bool {
	if s == nil {
		return false
	}

	for i := range s.List {
		if s.List[i].covers(id, line) {
			return true
		}
	}

	return false
}

func (s *Suppression) covers(id uint16, line int) bool {
	return s.id == id && s.From <= line && line <= s.To
}

// Apply drops the issues that a suppression covers, and adds one for each comment with a mistake or
// whose last day was before today, each suppression without a reason and each one that covers nothing.
// issues are in the order of their lines.
func (s *Suppressions) Apply(path string, issues []Issue, today Day) []Issue {
	if s == nil {
		return issues
	}

	kept := s.dropCovered(issues)

	s.Hidden, s.Days = len(issues)-len(kept), Days{}
	added := len(kept)
	kept = append(kept, s.problems...)

	asked, covers := false, false // about the comment: for its reason, and whether it covers something

	for i := range s.List {
		sup := &s.List[i]
		if !sup.repeat {
			asked, covers = false, s.commentCovers(i)

			if covers && sup.Until != 0 {
				kept = s.addExpired(kept, i, today)
			}
		}

		switch {
		case !sup.used && !covers && sup.idle != "":
			if !sup.repeat {
				kept = append(kept, sup.issue(InvalidSuppressionID, sup.idle))
			}
		case !sup.used:
			kept = append(kept, sup.issue(UnusedSuppressionID, sup.Rule))
		case sup.Reason == "" && !asked:
			asked = true
			kept = append(kept, sup.issue(InvalidSuppressionID,
				`suppression has no reason; write one after a colon: "`+sup.String()+`: <reason>"`))
		}
	}

	for i := added; i < len(kept); i++ {
		kept[i].Path = path
	}

	return kept
}

// commentCovers reports whether a suppression of a comment covers an issue. first is the one that comes first.
func (s *Suppressions) commentCovers(first int) bool {
	for i := first; i < len(s.List) && (i == first || s.List[i].repeat); i++ {
		if s.List[i].used {
			return true
		}
	}

	return false
}

// addExpired adds an issue, as severe as the worst that a comment covers, if its last day was before today. It
// leaves in Days only those with the same answer.
func (s *Suppressions) addExpired(kept []Issue, first int, today Day) []Issue {
	until := s.List[first].Until
	if until >= today {
		if s.Days.To == 0 || until < s.Days.To {
			s.Days.To = until
		}

		return kept
	}

	s.Days.From = max(s.Days.From, until+1)

	var worst Severity

	for i := first; i < len(s.List) && (i == first || s.List[i].repeat); i++ {
		if s.List[i].used {
			worst = max(worst, s.List[i].hides)
		}
	}

	issue := s.List[first].issue(ExpiredSuppressionID, until.String())
	issue.Severity = worst

	return append(kept, issue)
}

// String returns the comment for the suppression alone, without a reason.
func (s *Suppression) String() string {
	text := directivePrefix + s.name + " " + s.Rule
	if s.Until != 0 {
		text += " " + untilWord + " " + s.Until.String()
	}

	return text
}

// usualAround is how many suppressions cover a line in most files, at most.
const usualAround = 16

// dropCovered returns the issues that no suppression covers, and marks the suppressions that cover
// one. Both are in the order of their lines, so it only compares an issue with the suppressions
// around it: a file can have thousands of each.
func (s *Suppressions) dropCovered(issues []Issue) []Issue {
	around := make([]*Suppression, 0, usualAround)

	// The ones for the file come first, wherever their comment is.
	for i := range s.List {
		s.List[i].used = false

		if s.List[i].Scope == ScopeFile {
			around = append(around, &s.List[i])
		}
	}

	kept, next := issues[:0], 0

	for i := range issues {
		line := issues[i].LineNumber()

		for ; next < len(s.List) && s.List[next].From <= line; next++ {
			if s.List[next].Scope != ScopeFile {
				around = append(around, &s.List[next])
			}
		}

		around = slices.DeleteFunc(around, func(sup *Suppression) bool { return sup.To < line })
		covered := false

		for _, sup := range around {
			if sup.covers(issues[i].ID, line) {
				sup.used, sup.hides = true, issues[i].Severity
				covered = true
			}
		}

		if !covered {
			kept = append(kept, issues[i])
		}
	}

	return kept
}

// place is where a comment has the directive, up to the end of its name.
type place struct{ Line, Column, width int }

func (at place) issue(id uint16, arg string) Issue {
	return Issue{
		ID:        id,
		Severity:  SeverityWarn,
		Line:      uint32(at.Line),
		Column:    uint32(at.Column),
		EndColumn: uint32(at.Column + at.width),
		ArgStr1:   arg,
	}
}

// lintRules has the id of each rule that a comment can suppress, by name.
var lintRules = sync.OnceValue(func() map[string]uint16 {
	ids := make(map[string]uint16, len(registry))

	for _, rule := range AllRules() {
		if rule.Group != AlwaysOn {
			ids[rule.Name] = rule.ID
		}
	}

	return ids
})

// LintRules returns the names of the rules, sorted.
func LintRules() []string {
	names := make([]string, 0, len(lintRules()))
	for name := range lintRules() {
		names = append(names, name)
	}

	slices.Sort(names)

	return names
}

// ClosestRule returns the rule that a wrong name most likely stands for, or "".
func ClosestRule(name string) string { return suggest.Closest(name, LintRules()) }

// ParseSuppressions returns the suppressions in the comments of a file, or nil without any. src
// is the source of the file, parsed with its comments.
func ParseSuppressions(file *ast.File, fset *token.FileSet, src []byte) *Suppressions {
	if len(file.Comments) == 0 {
		return nil
	}

	p := suppressionParser{file: file, tokens: fset.File(file.Package), src: src}
	p.packageLine = p.line(p.tokens.Offset(file.Package))

	for _, group := range file.Comments {
		for i, comment := range group.List {
			if strings.Contains(comment.Text, toolName) {
				p.comment(group, i)
			}
		}
	}

	for _, start := range p.starts {
		if start.to > start.from { // one without a rule has an issue already
			p.report(start.at, `"//serenity:ignore-start" has no "//serenity:ignore-end"; it covers up to the end of the file`)
		}
	}

	if len(p.out.List)+len(p.out.problems) == 0 {
		return nil
	}

	return &p.out
}

// suppressionParser reads the comments of one file, in order. It works on offsets in the source:
// the text of a comment in the syntax tree has no carriage returns.
type suppressionParser struct {
	file        *ast.File
	tokens      *token.File
	src         []byte
	packageLine int
	out         Suppressions
	starts      []startComment // those still open
}

// startComment is a start comment and its suppressions, from and to in the list.
type startComment struct {
	at       place
	from, to int
}

func (p *suppressionParser) line(offset int) int {
	return p.tokens.PositionFor(p.tokens.Pos(offset), false).Line
}

// report adds an issue about a comment, and returns it.
func (p *suppressionParser) report(at place, format string, args ...any) *Issue {
	p.out.problems = append(p.out.problems, at.issue(InvalidSuppressionID, fmt.Sprintf(format, args...)))

	return &p.out.problems[len(p.out.problems)-1]
}

// comment reads the comment i of a group.
func (p *suppressionParser) comment(group *ast.CommentGroup, i int) {
	start := p.tokens.Offset(group.List[i].Pos())
	text := string(p.src[start:commentEnd(p.src, start)])

	d, ok := parseDirective(text)
	if !ok || d.follows && !p.endsCode(start) && !isForTool(text) {
		return
	}

	position := p.tokens.PositionFor(p.tokens.Pos(start+d.start), false)
	at := place{Line: position.Line, Column: position.Column, width: len(d.written)}

	if !slices.Contains(directiveNames, d.name) {
		p.report(at, "%q is not a suppression; use %q", d.written,
			directivePrefix+cmp.Or(suggest.Closest(d.name, directiveNames), ignore))

		return
	}

	if d.written != directivePrefix+d.name {
		p.reportForm(at, d, p.fix(group, i, d))
	}

	if d.name == ignoreEnd {
		if d.hasDay {
			p.report(at, `"//serenity:ignore-end" takes no date; write it in the "//serenity:ignore-start"`)
		}

		p.end(at, d.rules)

		return
	}

	// The comments of a group count as one: gofmt moves the directives of a doc comment to its end.
	sup := Suppression{
		place: at, Reason: d.reason, Until: p.until(at, d), From: p.line(p.tokens.Offset(group.Pos())), name: d.name,
	}

	switch d.name {
	case ignoreStart:
		sup.Scope, sup.To, sup.open = ScopeRange, p.tokens.LineCount(), true
	case ignoreFile:
		sup.Scope, sup.From, sup.To = ScopeFile, 1, p.tokens.LineCount()

		if at.Line >= p.packageLine {
			p.report(at, "a suppression for the file goes before the package clause")
		}
	default:
		p.scope(&sup, group, start, start+len(text))
	}

	first := len(p.out.List)
	p.add(at, sup, d)

	if d.name == ignoreStart {
		p.starts = append(p.starts, startComment{at: at, from: first, to: len(p.out.List)})
	}
}

// reportForm adds an issue about a comment that is text for Go. fix is nil when only a person can correct it.
func (p *suppressionParser) reportForm(at place, d directive, fix *Edit) {
	issue := p.report(at, "write %q instead of %q, so that go doc leaves it out", directivePrefix+d.name, d.written)
	issue.Fix = fix

	if fix != nil {
		issue.Flags = IssueFixableFlag
	} else {
		issue.ArgStr1 += "; all of it goes in one line, with nothing after it"
	}
}

// until returns the last day that a comment gives, or 0 without one, and reports what is not a day.
func (p *suppressionParser) until(at place, d directive) Day {
	if !d.hasDay {
		return 0
	}

	day := ParseDay(d.day)
	if day == 0 {
		p.report(at, `%q is not a day; "until" takes one as YYYY-MM-DD`, d.day)
	}

	return day
}

// add adds sup for each rule of a comment, and reports the names that are not rules.
func (p *suppressionParser) add(at place, sup Suppression, d directive) {
	if len(d.rules) == 0 {
		p.report(at, `suppression names no rule; write "%s%s <rule>: <reason>"`, directivePrefix, d.name)
	}

	for _, name := range d.rules {
		id, ok := lintRules()[name]
		if ok {
			sup.Rule, sup.id = name, id
			p.out.List = append(p.out.List, sup)
			sup.repeat = true

			continue
		}

		switch closest := ClosestRule(name); {
		case name == "all":
			p.report(at, `"all" is not a rule; name the rules, or skip the file with files.exclude in the config`)
		case slices.ContainsFunc(alwaysOn, func(rule RuleMetadata) bool { return rule.Name == name }):
			p.report(at, "%q cannot be suppressed", name)
		case closest != "":
			p.report(at, "unknown rule %q; did you mean %q?", name, closest)
		default:
			p.report(at, "unknown rule %q; the rules are in %s", name, version.DocsURL+"docs/rules")
		}
	}
}

// scope sets what a comment only for some code covers: its line when there is code on it, or the code below. start
// and end are the offsets of the comment.
func (p *suppressionParser) scope(sup *Suppression, group *ast.CommentGroup, start, end int) {
	if p.endsCode(start) || !p.endsLine(end) {
		sup.Scope, sup.From, sup.To = ScopeLine, p.line(start), p.line(end)
		return
	}

	sup.Scope = ScopeBlock

	// The comments of a group, such as those that document a function, all go with what is below. And without
	// code there, one of them can have the issue, such as a line that is too long.
	code := commentEnd(p.src, p.tokens.Offset(group.List[len(group.List)-1].Pos()))
	sup.To = p.line(code)

	if p.endsLine(code) {
		code = skipBlanks(p.src, code) + 1
	}

	code = skipBlanks(p.src, min(code, len(p.src)))

	if p.endsLine(code) {
		sup.idle = "suppression covers no code; put it right above the code, without a blank line between them, " +
			"or at the end of its line"

		return
	}

	sup.To = p.line(p.blockEnd(code))

	if sup.To == p.packageLine {
		sup.idle = `suppression covers only the package clause; use "//serenity:ignore-file" for the whole file`
	}
}

// blockEnd returns the end of the outermost node that starts at an offset, or the offset itself
// when none does. It only enters the nodes around it.
func (p *suppressionParser) blockEnd(offset int) int {
	pos := p.tokens.Pos(offset)

	i, _ := slices.BinarySearchFunc(p.file.Decls, pos, func(decl ast.Decl, pos token.Pos) int {
		if decl.End() <= pos {
			return -1
		}

		return 1
	})
	if i == len(p.file.Decls) {
		return offset
	}

	end := token.NoPos

	ast.Inspect(p.file.Decls[i], func(n ast.Node) bool {
		if n == nil || end.IsValid() || n.Pos() > pos || n.End() <= pos {
			return false
		}

		if n.Pos() == pos {
			end = n.End()
		}

		return !end.IsValid()
	})

	if !end.IsValid() {
		return offset
	}

	return p.tokens.Offset(end)
}

// end closes the suppressions of the last start still open, or only those of the rules it names.
func (p *suppressionParser) end(at place, names []string) {
	if len(names) == 0 {
		if len(p.starts) == 0 {
			p.report(at, `"//serenity:ignore-end" closes nothing; no "//serenity:ignore-start" is open`)
			return
		}

		last := p.starts[len(p.starts)-1]
		p.starts = p.starts[:len(p.starts)-1]

		for i := last.from; i < last.to; i++ {
			p.close(i, at.Line)
		}

		return
	}

	for _, name := range names {
		if !p.endRule(at.Line, name) {
			p.report(at, `no "//serenity:ignore-start" is open for %q`, name)
		}
	}
}

// endRule closes the last open suppression of a rule, and its start when it was the only one.
func (p *suppressionParser) endRule(line int, name string) bool {
	for s := len(p.starts) - 1; s >= 0; s-- {
		start := p.starts[s]
		list := p.out.List[start.from:start.to]

		i := slices.IndexFunc(list, func(sup Suppression) bool { return sup.open && sup.Rule == name })
		if i < 0 {
			continue
		}

		p.close(start.from+i, line)

		if !slices.ContainsFunc(list, func(sup Suppression) bool { return sup.open }) {
			p.starts = slices.Delete(p.starts, s, s+1)
		}

		return true
	}

	return false
}

func (p *suppressionParser) close(i, line int) {
	if sup := &p.out.List[i]; sup.open {
		sup.To, sup.open = line, false
	}
}

// endsCode reports whether the comment at start comes after code in its line.
func (p *suppressionParser) endsCode(start int) bool {
	lineStart := bytes.LastIndexByte(p.src[:start], '\n') + 1

	return len(bytes.Trim(p.src[lineStart:start], blanks+"\ufeff")) > 0
}

// endsLine reports whether only blanks are left between offset and the end of its line.
func (p *suppressionParser) endsLine(offset int) bool {
	offset = skipBlanks(p.src, offset)

	return offset >= len(p.src) || p.src[offset] == '\n'
}

// skipBlanks returns the offset of the first byte from offset on that is not a blank. A line
// break is not one.
func skipBlanks(src []byte, offset int) int {
	for offset < len(src) && (src[offset] == ' ' || src[offset] == '\t' || src[offset] == '\r') {
		offset++
	}

	return offset
}

// commentEnd returns the offset after the comment at start, without its line break.
func commentEnd(src []byte, start int) int {
	mark, size := "\n", 0
	if src[start+1] == '*' {
		mark, size = "*/", len("*/")
	}

	if i := bytes.Index(src[start+len("//"):], []byte(mark)); i >= 0 {
		return start + len("//") + i + size
	}

	return len(src)
}

// MayHaveSuppressions reports whether src has serenity: or serenity-, which are in every suppression comment. Runs ask
// that of each file, so it looks for the rarest of the letters: a search for the word would stop at every s.
func MayHaveSuppressions(src []byte) bool {
	const last = len(toolName) - 1

	for at := 0; ; at++ {
		i := bytes.IndexByte(src[at:], toolName[last])
		if i < 0 {
			return false
		}

		at += i
		isPrefix := at+1 < len(src) && (src[at+1] == ':' || src[at+1] == '-')

		if isPrefix && bytes.HasSuffix(src[:at], []byte(toolName[:last])) {
			return true
		}
	}
}

// WithoutSuppressions returns code without its suppression comments. A rule that takes a comment for a reason
// leaves them out: with one for that rule, it would say nothing, and the suppression would cover no issue.
func WithoutSuppressions(src []byte) []byte {
	if !MayHaveSuppressions(src) {
		return src
	}

	var (
		tokens scanner.Scanner
		file   = token.NewFileSet().AddFile("", -1, len(src))
		out    []byte
		last   int
	)

	tokens.Init(file, src, nil, scanner.ScanComments)

	for {
		pos, tok, text := tokens.Scan()

		if tok == token.EOF {
			return append(out, src[last:]...)
		}

		if tok != token.COMMENT {
			continue
		}

		if d, ok := parseDirective(text); ok {
			start := file.Offset(pos)
			out = append(out, bytes.TrimRight(src[last:start+d.start], blanks+"\n")...)
			last = commentEnd(src, start)
		}
	}
}

// directive is a suppression comment as written.
type directive struct {
	start   int    // its offset in the comment
	written string // what makes it one, up to the end of the name
	name    string // such as ignore-file, or another one, which is wrong
	follows bool   // whether something else comes before it in the comment
	rules   []string
	hasDay  bool   // whether it has the word until
	day     string // what comes after it, right or wrong
	reason  string
}

// cutDirective finds the directive of a comment, and returns what comes after its name. It also finds what was meant
// as one, but Go takes for text: // serenity:ignore, and @serenity-ignore, which was the form of the first versions.
func cutDirective(text string) (d directive, rest string, ok bool) {
	if rest, ok = strings.CutPrefix(text, directivePrefix); ok {
		if d.name, rest = cutName(rest); d.name != "" {
			d.written = text[:len(text)-len(rest)]
			return d, rest, true
		}
	}

	for at := 0; ; {
		i := strings.Index(text[at:], toolName)
		if i < 0 {
			return d, "", false
		}

		before, isOld := strings.CutSuffix(text[:at+i], "@")
		at += i + len(toolName)

		if rest = text[at:]; rest == "" || rest[0] != ':' && rest[0] != '-' {
			continue
		}

		d.name, rest = cutName(strings.TrimLeft(rest[1:], blanks))
		d.start = len(before)

		if d.name != ignore && !strings.HasPrefix(d.name, ignore+"-") {
			continue
		}

		before = strings.TrimRight(before, blanks)
		words := strings.TrimRight(before, "/")

		switch {
		case before == "/*":
			d.start = 0
		case len(before)-len(words) >= len("//"):
			d.start = len(words)
		case !isOld:
			continue
		}

		d.written = text[d.start : len(text)-len(rest)]
		before = strings.Trim(text[:d.start], "/*\n"+blanks)
		d.follows = before != ""
		isQuoted := strings.HasSuffix(before, "`") || strings.HasSuffix(before, `"`)
		// A comment inside of another one, turned off with the code around it.
		isInside := d.start > 0 && (text[1] == '/' && !d.follows || text[1] == '*' && text[d.start] == '/')

		return d, rest, !isQuoted && !isInside
	}
}

// parseDirective reads a comment. One that starts with a directive counts even when it is wrong, to say so. After
// something else, only the name of a rule tells it from prose about directives.
func parseDirective(text string) (directive, bool) {
	d, rest, ok := cutDirective(text)
	if !ok {
		return d, false
	}

	rest, _, _ = strings.Cut(rest, "\n")

	if strings.HasPrefix(text, "/*") {
		rest = strings.TrimSuffix(rest, "*/")
	}

	for more := true; more; {
		var name string

		name, rest = cutName(strings.TrimLeft(rest, blanks))
		rest = strings.TrimLeft(rest, blanks)

		if name == untilWord {
			d.hasDay = true
			d.day, rest = cutDay(rest)

			break
		}

		if name != "" {
			d.rules = append(d.rules, name)
		}

		if rest, more = strings.CutPrefix(rest, ","); !more {
			word, _ := cutName(rest)
			more = word == untilWord
		}
	}

	if reason, ok := strings.CutPrefix(rest, ":"); ok {
		d.reason = strings.TrimSpace(reason)
	}

	return d, !d.follows || len(d.rules) > 0 && lintRules()[d.rules[0]] != 0
}

// isForTool reports whether a comment is for another tool, such as //nolint:errcheck.
func isForTool(text string) bool {
	_, is := ast.ParseDirective(0, text)

	return is || strings.HasPrefix(text, "//nolint")
}

// fix returns the edits that make a directive of the comment i of a group, or nil when only a person can.
func (p *suppressionParser) fix(group *ast.CommentGroup, i int, d directive) *Edit {
	start := p.tokens.Offset(group.List[i].Pos())
	end := commentEnd(p.src, start)
	from := start + d.start
	fix := &Edit{Text: directivePrefix + d.name, Start: uint32(from), End: uint32(from + len(d.written))}

	if text := p.src[start:end]; text[1] == '*' {
		if d.start > 0 || bytes.IndexByte(text, '\n') >= 0 || !p.endsLine(end) {
			return nil
		}

		text = bytes.TrimRight(bytes.TrimSuffix(text, []byte("*/")), blanks)

		return fix.Then(&Edit{Start: uint32(start + len(text)), End: uint32(end)})
	}

	// The text below may be the rest of the reason, and a directive has only one line.
	if i+1 < len(group.List) && isText(group.List[i+1].Text) {
		return nil
	}

	return fix
}

// isText reports whether a comment has something for people.
func isText(comment string) bool {
	_, isOurs := parseDirective(comment)

	return !isOurs && !isForTool(comment) && strings.Trim(comment, "/"+blanks) != ""
}

// cutName splits s after the letters, digits, dashes and underscores it starts with.
func cutName(s string) (name, rest string) {
	for i, c := range []byte(s) {
		if !(c == '-' || c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z') {
			return s[:i], s[i:]
		}
	}

	return s, ""
}

// cutDay splits s at the colon that comes after a day, or without one after its first word.
func cutDay(s string) (day, rest string) {
	end := strings.IndexByte(s, ':')
	if end < 0 {
		end = strings.IndexAny(s, blanks)
	}

	if end < 0 {
		return s, ""
	}

	return strings.TrimRight(s[:end], blanks), s[end:]
}

func GetRuleName(id uint16) string {
	meta, ok := GetMetadata(id)
	if !ok {
		return ""
	}

	return meta.Name
}
