package linter

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"iter"
	"maps"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/serenitysz/serenity/internal/rules"
)

// harmlessChange is another way to write the same code, which has the same issues.
type harmlessChange struct {
	name  string
	apply func(src map[string]string) map[string]string
	// moves is set when the code goes to other lines, and odd when nobody writes it so: a rule can say less about
	// that, but nothing new.
	moves, odd bool
	// matters are the rules that the change does matter to, with the reason.
	matters map[string]string
}

const (
	aboutLines    = "it counts the characters or the lines"
	aboutLayout   = "it is about blank lines, or about what is in one line"
	aboutComments = "it is about where the comments are"
	aboutName     = "it is about the name"
	readsText     = "it looks for a name in the text of the package, and says nothing when in doubt"
	readsLayout   = "it looks for names in the text, as gofmt writes it"
	aboutFiles    = "it counts what a file has"
)

var harmlessChanges = []harmlessChange{
	{name: "CRLF", apply: eachFile(func(src string) string { return strings.ReplaceAll(src, "\n", "\r\n") })},
	{name: "byte order mark", apply: eachFile(func(src string) string { return "\ufeff" + src })},
	{name: "no line break at the end", apply: eachFile(func(src string) string { return strings.TrimRight(src, "\n") })},
	{
		name:  "no indentation",
		apply: eachFile(withoutIndentation),
		matters: map[string]string{
			"max-line-length": aboutLines, "no-padded-blocks": "an empty line can come after a condition that is as far to the right as the code",
		},
	},
	{
		name: "blank lines", moves: true,
		apply: eachFile(func(src string) string { return afterEachLine(src, "\n") }),
		matters: map[string]string{
			"max-func-lines": aboutLines, "use-early-return": aboutLines, "no-multiline-if-init": aboutLines,
			"no-padded-blocks": aboutLayout, "no-blank-imports": aboutComments,
		},
	},
	{
		name: "comments between the lines", moves: true,
		apply: eachFile(func(src string) string { return afterEachLine(src, "\n// A comment.\n\n") }),
		matters: map[string]string{
			"max-func-lines": aboutLines, "use-early-return": aboutLines, "no-multiline-if-init": aboutLines,
			"no-padded-blocks": aboutLayout, "min-comment-density": aboutComments, "no-blank-imports": aboutComments,
			"no-redundant-bool-if": aboutComments, "no-redundant-if-return": aboutComments, "no-useless-fallthrough": aboutComments,
		},
	},
	{
		name: "comments between the tokens", moves: true, odd: true,
		apply:   eachFile(func(src string) string { return afterEachToken(src, " /* a comment */") }),
		matters: map[string]string{"max-line-length": aboutLines, "no-explicit-gc": readsLayout},
	},
	{
		name: "line breaks between the tokens", moves: true, odd: true,
		apply: eachFile(withLineBreaks),
		matters: map[string]string{
			"max-line-length": aboutLines, "max-func-lines": aboutLines, "max-file-lines": aboutLines, "no-explicit-gc": readsLayout,
			"min-comment-density": aboutLines, "use-early-return": aboutLines, "no-multiline-if-init": aboutLines, "no-padded-blocks": aboutLayout,
		},
	},
	{
		name: "one line", moves: true, odd: true,
		apply: eachFile(inOneLine),
		matters: map[string]string{
			"max-line-length": aboutLines, "max-func-lines": aboutLines, "use-early-return": aboutLines, "use-new": aboutLines,
			"use-param-type-style": aboutLayout, "use-result-type-style": aboutLayout, "no-blank-imports": aboutComments,
			"use-exported-comments": aboutComments, "use-file-header": aboutComments, "use-package-comments": aboutComments,
			"no-explicit-gc": readsLayout,
		},
	},
	{
		name:  "another package name",
		apply: eachFile(renamePackage),
		matters: map[string]string{
			"no-repeated-package-name": aboutName, "no-restricted-characters": aboutName, "no-std-package-names": aboutName,
			"no-vague-package-names": aboutName, "use-matching-package-name": aboutName, "use-package-comments": aboutName,
			"use-package-name-format": aboutName,
		},
	},
	{
		name:  "other file names",
		apply: renameFiles,
		matters: map[string]string{
			"no-redundant-build-tags": aboutName, "use-file-name-pattern": aboutName, "no-std-package-names": "it reports the first file of a package",
		},
	},
	{
		name: "more declarations", moves: true,
		apply:   withMoreDeclarations,
		matters: map[string]string{"max-file-lines": aboutFiles, "max-exported-structs": aboutFiles, "min-comment-density": aboutFiles},
	},
	{
		name:  "next to another file",
		apply: withAnotherFile,
		matters: map[string]string{
			"use-package-comments": "it reports the first file of a package", "use-file-header": "the other file has none",
		},
	},
}

func eachFile(change func(src string) string) func(map[string]string) map[string]string {
	return func(src map[string]string) map[string]string {
		changed := map[string]string{}
		for name, text := range src {
			changed[name] = change(text)
		}

		return changed
	}
}

// tokens yields the tokens of a file with their offsets. That of a line break which stands for a semicolon
// is "\n".
func tokens(src string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		var s scanner.Scanner

		file := token.NewFileSet().AddFile("", -1, len(src))
		s.Init(file, []byte(src), nil, scanner.ScanComments)

		for {
			pos, tok, text := s.Scan()
			if tok == token.EOF {
				return
			}

			if text == "" {
				text = tok.String()
			}

			if !yield(file.Offset(pos), text) {
				return
			}
		}
	}
}

func isComment(text string) bool {
	return strings.HasPrefix(text, "//") || strings.HasPrefix(text, "/*")
}

// between returns a file with change applied to each stretch between two tokens. It gets the token before it,
// "" at the start of the file, and whether a line break in it ends a statement or a declaration.
func between(src string, change func(before, blank string, ends bool) string) string {
	var b strings.Builder

	last, before, ends := 0, "", false

	for at, text := range tokens(src) {
		if text == "\n" {
			ends = true
			continue
		}

		blank := src[last:at]
		last = min(at+len(text), len(src))

		b.WriteString(change(before, blank, ends))
		b.WriteString(src[at:last])

		// The line goes on when a comment follows what ends it.
		ends = ends && isComment(text) && !strings.Contains(blank, "\n")
		before = text
	}

	b.WriteString(change(before, src[last:], ends))

	return b.String()
}

var indentation = regexp.MustCompile(`\n[\t ]+`)

func withoutIndentation(src string) string {
	return between(src, func(_, blank string, _ bool) string { return indentation.ReplaceAllString(blank, "\n") })
}

// afterEachLine writes more after each line break that ends a statement or a declaration.
func afterEachLine(src, more string) string {
	return between(src, func(_, blank string, ends bool) string {
		if !ends {
			return blank
		}

		return strings.Replace(blank, "\n", "\n"+more, 1)
	})
}

func afterEachToken(src, more string) string {
	return between(src, func(before, blank string, _ bool) string {
		if before == "" || isComment(before) {
			return blank
		}

		return more + blank
	})
}

// withLineBreaks writes a line break after each token that Go puts no semicolon after.
func withLineBreaks(src string) string {
	if rules.MayHaveSuppressions([]byte(src)) {
		return src // it covers a line
	}

	return between(src, func(before, blank string, _ bool) string {
		if before != "" && strings.Contains("+ - * / % & | ^ << >> &^ += -= && || <- == < > = ! != <= >= := ... ( [ , .", before) {
			return "\n" + blank
		}

		return blank
	})
}

// directive matches a comment that is for a tool, which has to be at the start of a line.
var directive = regexp.MustCompile(`^//([a-z]+:\w|line |export |extern | Code generated| \+build )`)

// endsStatement reports whether Go puts a semicolon after a token at the end of a line.
func endsStatement(text string) bool {
	switch text {
	case "break", "continue", "fallthrough", "return", "++", "--", ")", "]", "}":
		return true
	}

	return !token.IsKeyword(text) && (text[0] == '_' || text[0] == '"' || text[0] == '`' || text[0] == '\'' || text[0] >= 0x80 ||
		unicode.IsLetter(rune(text[0])) || unicode.IsDigit(rune(text[0])) || len(text) > 1 && text[0] == '.' && text != "...")
}

// randomLayout writes the tokens of a file with any blanks, line breaks and comments between them. Rules can
// find something else in it, since many compare code by its text, which gofmt writes in one way.
func randomLayout(seed uint64) harmlessChange {
	apply := func(src string) string {
		if rules.MayHaveSuppressions([]byte(src)) {
			return src // it covers a line
		}

		var b strings.Builder

		rng := rand.New(rand.NewPCG(seed, uint64(len(src))))
		pick := func(options ...string) { b.WriteString(options[rng.IntN(len(options))]) }
		before, ended := "}", false

		for _, text := range tokens(src) {
			switch {
			case text == "\n" && ended:
				continue // the comment before it ends the line
			case text == "\n":
				pick(";", "\n", "\n\n", " // a comment\n", "; // a comment\n", " /* a comment */\n", "; /* a comment */", "\n/* a comment */")
				continue
			case directive.MatchString(text):
				b.WriteString("\n" + text + "\n")

				ended = true

				continue
			case strings.HasPrefix(text, "//"):
				b.WriteString(" " + text + "\n")

				ended = true

				continue
			}

			ended = false

			if !isComment(text) && !endsStatement(before) {
				pick("", "", "", "\n", "\n\n", " // a comment\n")
			}

			pick(" ", " ", " ", "\t", " /* a comment */ ")
			b.WriteString(text)

			if before = text; isComment(text) {
				before = "}"
			}
		}

		return b.String() + "\n"
	}

	return harmlessChange{
		name:  fmt.Sprintf("random layout %d", seed),
		apply: eachFile(apply),
		moves: true,
	}
}

// inOneLine writes a file with only the line breaks that a directive needs.
func inOneLine(src string) string {
	if rules.MayHaveSuppressions([]byte(src)) {
		return src // it covers a line
	}

	var b strings.Builder

	before := ""

	for _, text := range tokens(src) {
		switch {
		case text == "\n" && directive.MatchString(before): // the line break before it ends the statement
		case text == "\n":
			b.WriteString(";")
		case directive.MatchString(text):
			b.WriteString("\n" + text + "\n")
		case strings.HasPrefix(text, "//"):
			b.WriteString(" /*" + strings.ReplaceAll(text[2:], "*/", "") + "*/")
		case strings.HasPrefix(text, "/*"):
			b.WriteString(" " + strings.ReplaceAll(text, "\n", " "))
		default:
			b.WriteString(" " + text)
		}

		before = text
	}

	return b.String()
}

// clauseOf returns the package clause of a file, and where its name is.
func clauseOf(src string) (clause string, start, end int) {
	file, err := parser.ParseFile(token.NewFileSet(), "", src, parser.PackageClauseOnly)
	if err != nil {
		return "", 0, 0
	}

	return "package " + file.Name.Name, int(file.Name.Pos() - file.FileStart), int(file.Name.End() - file.FileStart)
}

func renamePackage(src string) string {
	clause, start, end := clauseOf(src)

	switch {
	case clause == "package main":
		return src
	case strings.HasSuffix(clause, "_test"):
		return src[:start] + "another_test" + src[end:]
	}

	return src[:start] + "another" + src[end:]
}

// renameFiles gives the files the other order.
func renameFiles(src map[string]string) map[string]string {
	renamed, names := map[string]string{}, slices.Sorted(maps.Keys(src))
	for i, name := range names {
		renamed[fmt.Sprintf("f%02d_%s", len(names)-i, name)] = src[name]
	}

	return renamed
}

const moreDeclarations = `
// Unrelated is one more type.
type Unrelated struct{ name string }

// Label returns the name.
func (u *Unrelated) Label() string { return u.name }
`

// withMoreDeclarations writes some after the imports of each file and at its end.
func withMoreDeclarations(src map[string]string) map[string]string {
	changed := map[string]string{}

	for i, name := range slices.Sorted(maps.Keys(src)) {
		text, more := src[name], func(name string) string {
			return strings.ReplaceAll(moreDeclarations, "Unrelated", fmt.Sprint(name, i))
		}

		at := len(text)

		if file, err := parser.ParseFile(token.NewFileSet(), "", text, parser.ImportsOnly); err == nil {
			end := file.Name.End()
			for _, decl := range file.Decls {
				end = decl.End()
			}

			line, _, _ := strings.Cut(text[end-file.FileStart:], "\n")
			at = min(int(end-file.FileStart)+len(line)+1, len(text))
		}

		changed[name] = text[:at] + more("Before") + "\n" + text[at:] + more("After")
	}

	return changed
}

func withAnotherFile(src map[string]string) map[string]string {
	changed := maps.Clone(src)

	for _, name := range slices.Sorted(maps.Keys(src)) {
		clause, _, _ := clauseOf(src[name])
		clause += "\n"
		changed["a_first.go"] = clause + strings.ReplaceAll(moreDeclarations, "Unrelated", "First")
		changed["z_last.go"] = clause + strings.ReplaceAll(moreDeclarations, "Unrelated", "Last")

		break
	}

	return changed
}

// code is a token of a file.
type code struct {
	at   int
	text string
	decl int // the number of the declaration that has it
}

// codeOf returns the tokens of a file but comments and semicolons. The name of the package is "_".
func codeOf(src string) (all []code) {
	depth, decl, before := 0, 0, ""

	for at, text := range tokens(src) {
		if text == "\n" || text == ";" || isComment(text) {
			continue
		}

		switch text {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		case "const", "func", "import", "type", "var":
			if depth == 0 {
				decl++
			}
		}

		if before == "package" {
			text = "_"
		}

		all, before = append(all, code{at, text, decl}), text
	}

	return all
}

var (
	lineInMessage  = regexp.MustCompile(`\bline [0-9]+`)
	addedToMessage = strings.NewReplacer("/* a comment */", "", " ", "", `\n`, "")
)

// placed returns the issues with the code that is where they are. Their lines are in it only when no code moved.
func placed(issues []rules.Issue, src map[string]string, c harmlessChange) (all []string) {
	const shown = 6 // tokens

	for name, text := range src {
		tokens, lines := codeOf(text), []int{0}

		for i := range len(text) {
			if text[i] == '\n' {
				lines = append(lines, i+1)
			}
		}

		for _, issue := range issues {
			if baseName(issue.Path) != name || c.matters[rules.GetRuleName(issue.ID)] != "" {
				continue
			}

			message := rules.FormatMessage(issue)

			start := lines[issue.Line-1] + int(issue.Column) - 1
			if start == 0 {
				start = len(text) - len(strings.TrimPrefix(text, "\ufeff"))
			}

			if c.moves {
				message = lineInMessage.ReplaceAllString(message, "line") + " at"
			} else {
				message = fmt.Sprintf("%d: %s at", issue.Line, message)
			}

			if i, ok := slices.BinarySearchFunc(tokens, start, func(c code, at int) int { return c.at - at }); ok {
				for _, c := range tokens[i:min(i+shown, len(tokens))] {
					if c.decl == tokens[i].decl {
						message += " " + c.text
					}
				}
			} else {
				line, _, _ := strings.Cut(text[start:], "\n")
				message += " " + strings.TrimRight(line, "\r")
			}

			if c.moves {
				message = addedToMessage.Replace(message)
			} else if issue.EndColumn > 0 {
				message += fmt.Sprintf(" %q", text[start:lines[issue.Line-1]+int(issue.EndColumn)-1])
			}

			all = append(all, message)
		}
	}

	slices.Sort(all)

	return all
}

func baseName(path string) string { return path[strings.LastIndexAny(path, `/\`)+1:] }

func TestHarmlessChanges(t *testing.T) {
	t.Parallel()

	for _, f := range sampled(fixtures(t)) {
		l := New(f.cfg, Options{})
		found := lint(t, l, f.src)

		for _, c := range harmlessChanges {
			t.Run(f.name+"/"+c.name, func(t *testing.T) {
				changed := c.apply(f.src)

				for name, src := range changed {
					if _, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution); err != nil {
						t.Fatalf("the change does not work: %v\n%s", err, src)
					}
				}

				got, want := placed(lint(t, l, changed), changed, c), placed(found, f.src, c)
				if c.odd {
					want = slices.DeleteFunc(want, func(line string) bool { return !slices.Contains(got, line) })
				}

				compareLines(t, got, want)
			})
		}
	}
}

// The files of a package are one text for the compiler, so it does not matter which one has a declaration.
func TestDeclarationsInFilesOfTheirOwn(t *testing.T) {
	t.Parallel()

	matters := map[string]string{
		"use-package-comments":          "it is about the package clauses",
		"use-file-name-pattern":         aboutName,
		"no-import-shadowing":           "each file has imports of its own",
		"use-import-alias-pattern":      "each file has imports of its own",
		"use-consistent-receiver-names": "it looks at the methods of one file",
		"use-exported-comments":         "Len, Less and Swap are only known to be of sort.Interface when they are together",
		"no-waitgroup-go-misuse":        "a type of another file says nothing when this one does not import its package",
		"no-sync-by-value":              "it does not look for the lock in the types that a type of another file is made of",
		"max-exported-structs":          aboutFiles,
		"max-file-lines":                aboutFiles,
		"min-comment-density":           aboutFiles,
		"no-repeated-strings":           aboutFiles,
	}

	for _, rule := range rules.AllRules() {
		if rule.Group == "Imports" {
			matters[rule.Name] = "each file has imports of its own"
		}
	}

	for _, f := range fixtures(t) {
		t.Run(f.name, func(t *testing.T) {
			split := splitDeclarations(f.src)
			if split == nil {
				t.Skip("a file is more than its declarations")
			}

			c := harmlessChange{moves: true, matters: matters}
			l := New(f.cfg, Options{})

			// The imports come more than once.
			got, want := placed(lint(t, l, split), split, c), placed(lint(t, l, f.src), f.src, c)
			compareLines(t, slices.Compact(got), slices.Compact(want))
		})
	}
}

// splitDeclarations returns a file for each declaration, with the imports that it uses, or nil when a comment
// says something of a whole file.
func splitDeclarations(src map[string]string) map[string]string {
	split := map[string]string{}

	for _, name := range slices.Sorted(maps.Keys(src)) {
		text := src[name]

		file, err := parser.ParseFile(token.NewFileSet(), "", text, parser.SkipObjectResolution|parser.ParseComments)
		if err != nil || ast.IsGenerated(file) || rules.MayHaveSuppressions([]byte(text)) || strings.Contains(text, "//go:build") ||
			strings.Contains(text, `import "C"`) {
			return nil
		}

		clause := "package " + file.Name.Name + "\n\n"
		last := int(file.Name.End() - file.FileStart)
		rest := ""

		for i, decl := range file.Decls {
			part := text[last : decl.End()-file.FileStart]
			last = int(decl.End() - file.FileStart)

			// What is in the line after it.
			line, _, _ := strings.Cut(text[last:], "\n")
			if strings.Count(line, "/*") != strings.Count(line, "*/") {
				return nil
			}

			part += line + "\n"
			last += len(line)

			if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.IMPORT {
				rest += part
				continue
			}

			imports, used := "", namesIn(part)

			for _, spec := range file.Imports {
				if name := rules.ImportName(spec); used[name] || name == "." {
					imports += "import " + text[spec.Pos()-file.FileStart:spec.End()-file.FileStart] + "\n"
				}
			}

			split[fmt.Sprintf("%02d_%s", i, name)] = clause + imports + part
		}

		split["zz_"+name] = clause + rest + text[last:]
	}

	return split
}

var moreParentheses = harmlessChange{name: "more parentheses", apply: eachFile(inParentheses)}

// inParentheses writes ( and ) around the values of a file, where gofmt leaves them.
func inParentheses(src string) string {
	file, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution)
	if err != nil {
		return src
	}

	opened, closed := map[int]int{}, map[int]int{} // how many are at an offset

	wrap := func(list ...ast.Expr) {
		for _, expr := range list {
			switch e := expr.(type) {
			case nil, *ast.BasicLit, *ast.Ident, *ast.KeyValueExpr:
				continue
			case *ast.CompositeLit:
				if e.Type == nil {
					continue // {1, 2} in a list
				}
			case *ast.TypeAssertExpr:
				if e.Type == nil {
					continue // x.(type)
				}
			}

			opened[int(expr.Pos()-file.FileStart)]++
			closed[int(expr.End()-file.FileStart)]++
		}
	}

	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncType, *ast.InterfaceType, *ast.StructType:
			return false
		case *ast.AssignStmt:
			wrap(n.Rhs...)
		case *ast.BinaryExpr:
			wrap(n.X, n.Y)
		case *ast.CallExpr:
			wrap(n.Args...)
		case *ast.CaseClause:
			wrap(n.List...)
		case *ast.IncDecStmt:
			wrap(n.X)
		case *ast.IndexExpr:
			wrap(n.Index)
		case *ast.KeyValueExpr:
			wrap(n.Value)
		case *ast.ReturnStmt:
			wrap(n.Results...)
		case *ast.SendStmt:
			wrap(n.Value)
		case *ast.StarExpr:
			wrap(n.X)
		case *ast.UnaryExpr:
			wrap(n.X)
		case *ast.ValueSpec:
			wrap(n.Values...)
		}

		return true
	})

	var b strings.Builder

	for i := range len(src) + 1 {
		b.WriteString(strings.Repeat(")", closed[i]) + strings.Repeat("(", opened[i]))

		if i < len(src) {
			b.WriteByte(src[i])
		}
	}

	return b.String()
}

// More parentheses can hide an issue from a rule, but they never add one.
func TestMoreParentheses(t *testing.T) {
	t.Parallel()

	for _, f := range fixtures(t) {
		t.Run(f.name, func(t *testing.T) {
			l := New(f.cfg, Options{})
			changed := eachFile(inParentheses)(f.src)

			for name, src := range changed {
				if _, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution); err != nil {
					t.Fatalf("the change does not work: %v\n%s", err, src)
				}
			}

			if added := missing(rulesByLine(lint(t, l, f.src)), rulesByLine(lint(t, l, changed))); len(added) > 0 {
				t.Errorf("new issues:\n%s", strings.Join(added, "\n"))
			}
		})
	}
}

func rulesByLine(issues []rules.Issue) (all []string) {
	for _, issue := range issues {
		all = append(all, fmt.Sprintf("%s:%d: %s", baseName(issue.Path), issue.Line, rules.GetRuleName(issue.ID)))
	}

	slices.Sort(all)

	return all
}
