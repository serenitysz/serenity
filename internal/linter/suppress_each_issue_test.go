package linter

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// sourceLine is a line of a file.
type sourceLine struct {
	text   string
	number int // where it was at the start, or 0 for a new one
	// startsInside and endsInside are set when a token, such as a raw string, goes over the break before or after
	// the line. hasComment is set when a line comment ends it.
	startsInside, endsInside, hasComment bool
}

func linesOf(src string) []sourceLine {
	var lines []sourceLine

	for text := range strings.SplitSeq(src, "\n") {
		lines = append(lines, sourceLine{text: text, number: len(lines) + 1})
	}

	line, last := 0, 0

	for start, text := range tokens(src) {
		line += strings.Count(src[last:start], "\n")
		last = start

		if text != "\n" {
			for i := range strings.Count(text, "\n") {
				lines[line+i].endsInside, lines[line+i+1].startsInside = true, true
			}
		}

		lines[line].hasComment = lines[line].hasComment || strings.HasPrefix(text, "//")
	}

	return lines
}

const notEmpty = "it is about an empty line, and one with a comment is not"

// suppressings are the ways to write a suppression for the issues of a line, which is at an index. Each returns
// the new lines, or nil when a comment cannot be there. hides reports whether it hides those of another line.
var suppressings = []struct {
	name  string
	apply func(lines []sourceLine, at int, rule string) []sourceLine
	hides func(src string, line, suppressed int) bool
	// matters are the rules that find something else in the code with the comment, with the reason.
	matters map[string]string
}{
	{
		name: "at the end of the line",
		apply: func(lines []sourceLine, at int, rule string) []sourceLine {
			if lines[at].endsInside || lines[at].hasComment {
				return nil
			}

			lines[at].text += " // @serenity-ignore " + rule + ": a reason"

			return lines
		},
		hides: func(_ string, line, suppressed int) bool { return line == suppressed },
	},
	{
		name: "before the code of the line",
		apply: func(lines []sourceLine, at int, rule string) []sourceLine {
			code := strings.TrimSpace(lines[at].text)
			if lines[at].startsInside || code == "" || strings.HasPrefix(code, "//") {
				return nil
			}

			lines[at].text = "/* @serenity-ignore " + rule + ": a reason */ " + lines[at].text

			return lines
		},
		hides: func(_ string, line, suppressed int) bool { return line == suppressed },
		matters: map[string]string{
			"max-line-length":    "the path of an import, which has to be in one line, moves to the right",
			"no-confusing-names": "it looks for func at the start of the lines",
			"no-padded-blocks":   notEmpty,
		},
	},
	{
		name: "above the code",
		apply: func(lines []sourceLine, at int, rule string) []sourceLine {
			if lines[at].startsInside || strings.HasPrefix(lines[at].text, "package ") {
				return nil
			}

			return slices.Insert(lines, at, sourceLine{text: "// @serenity-ignore " + rule + ": a reason"})
		},
		hides: func(src string, line, suppressed int) bool {
			return suppressed <= line && line <= lastLineBelow(src, suppressed)
		},
		matters: map[string]string{"no-padded-blocks": notEmpty},
	},
	{
		name: "in a range",
		apply: func(lines []sourceLine, at int, rule string) []sourceLine {
			if lines[at].startsInside || lines[at].endsInside {
				return nil
			}

			lines = slices.Insert(lines, at+1, sourceLine{text: "// @serenity-ignore-end"})

			return slices.Insert(lines, at, sourceLine{text: "// @serenity-ignore-start " + rule + ": a reason"})
		},
		hides:   func(_ string, line, suppressed int) bool { return line == suppressed },
		matters: map[string]string{"no-padded-blocks": notEmpty},
	},
	{
		name: "for the file",
		apply: func(lines []sourceLine, _ int, rule string) []sourceLine {
			return slices.Insert(lines, 0, sourceLine{text: "// @serenity-ignore-file " + rule + ": a reason"})
		},
		hides: func(string, int, int) bool { return true },
	},
}

// lastLineBelow returns the last line that a suppression above a line covers: the one of the outermost node that
// starts there, or below the comments that do. Without a node, it is the last one of the comments.
func lastLineBelow(src string, line int) int {
	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, "a.go", src, parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		return line
	}

	lineOf := func(pos token.Pos) int { return fset.PositionFor(pos, false).Line }
	last := line

	for _, group := range file.Comments {
		start := fset.PositionFor(group.Pos(), false)
		if start.Line <= line && line <= lineOf(group.End()) && isFirst(src, start.Offset) {
			last = lineOf(group.End())
			line = last + 1

			break
		}
	}

	if line == lineOf(file.Package) {
		return line
	}

	found := false

	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil || found {
			return false
		}

		start := fset.PositionFor(n.Pos(), false)

		switch n.(type) {
		case *ast.CommentGroup:
			return false
		case *ast.File:
		default:
			if start.Line == line && isFirst(src, start.Offset) {
				last, found = lineOf(n.End()), true
			}
		}

		return true
	})

	return last
}

// isFirst reports whether only blanks are before an offset in its line.
func isFirst(src string, offset int) bool {
	before := src[:offset]
	return strings.TrimSpace(before[strings.LastIndexByte(before, '\n')+1:]) == ""
}

// wantComment is the comment that says what a golden file wants, where the suppression goes.
var wantComment = regexp.MustCompile("[ \t]*" + wantMarker + ".*")

// Each way to write a suppression hides the issue that it is for, those of the same rule in the lines that it
// covers, and no other. It also names a rule that finds nothing, and there is an issue about that.
func TestSuppressEachIssue(t *testing.T) {
	t.Parallel()

	for _, f := range sampled(fixtures(t)) {
		if f.name == "suppressions" {
			continue // it has some already
		}

		for name, src := range f.src {
			f.src[name] = wantComment.ReplaceAllString(src, "")
		}

		before := linted{f, lint(t, New(f.cfg, Options{}), f.src)}

		for i := range suppressings {
			t.Run(f.name+"/"+suppressings[i].name, func(t *testing.T) {
				for _, issue := range before.issues {
					before.checkSuppressed(t, issue, i)
				}
			})
		}
	}
}

// linted is a golden folder with its issues.
type linted struct {
	fixture
	issues []rules.Issue
}

// checkSuppressed suppresses one of the issues, in the way at an index of suppressings.
func (f linted) checkSuppressed(t *testing.T, issue rules.Issue, way int) {
	t.Helper()

	name, line, w := baseName(issue.Path), int(issue.Line), &suppressings[way]

	// For Go, a comment in the line of a declaration takes the place of the one above it. And one more comment can
	// be all that a file needs.
	meta, _ := rules.GetMetadata(issue.ID)
	if meta.Group == rules.AlwaysOn || w.name == "before the code of the line" && meta.Group == "Comments" ||
		meta.Name == "min-comment-density" || w.matters[meta.Name] != "" {
		return
	}

	idle := rules.LintRules()[slices.IndexFunc(rules.LintRules(), func(rule string) bool {
		return !slices.ContainsFunc(f.issues, func(i rules.Issue) bool { return rules.GetRuleName(i.ID) == rule })
	})]

	lines := w.apply(linesOf(f.src[name]), line-1, meta.Name+", "+idle)
	if lines == nil {
		return
	}

	var want, got []string

	texts := make([]string, len(lines))
	for i := range lines {
		texts[i] = lines[i].text

		if strings.Contains(texts[i], idle+": a reason") {
			want = append(want, fmt.Sprintf("%s:%d: unused-suppression", name, lines[i].number))
		}
	}

	changed := maps.Clone(f.src)
	changed[name] = strings.Join(texts, "\n")

	for _, i := range f.issues {
		if baseName(i.Path) != name || i.ID != issue.ID || !w.hides(f.src[name], int(i.Line), line) {
			want = append(want, fmt.Sprintf("%s:%d: %s", baseName(i.Path), i.Line, rules.GetRuleName(i.ID)))
		}
	}

	for _, i := range lint(t, New(f.cfg, Options{}), changed) {
		number := int(i.Line)
		if baseName(i.Path) == name {
			number = lines[number-1].number
		}

		got = append(got, fmt.Sprintf("%s:%d: %s", baseName(i.Path), number, rules.GetRuleName(i.ID)))
	}

	slices.Sort(want)
	slices.Sort(got)

	if !slices.Equal(got, want) {
		t.Errorf("with a suppression of %s for line %d of %s there are\n%s\nand not\n%s\nin\n%s", meta.Name, line, name,
			strings.Join(missing(want, got), "\n"), strings.Join(missing(got, want), "\n"), changed[name])
	}
}
