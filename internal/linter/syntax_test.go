package linter

import (
	"fmt"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// goTestFiles returns the files that Go itself is tested with, by their path in it. There are none where Go is
// installed without them.
func goTestFiles(tb testing.TB) map[string]string {
	tb.Helper()

	files := map[string]string{}

	for _, dir := range []string{
		"src/go/parser/testdata", "src/go/printer/testdata", "src/go/doc/testdata", "src/internal/types/testdata",
		"src/cmd/compile/internal/syntax/testdata", "src/cmd/gofmt/testdata", "test",
	} {
		_ = filepath.WalkDir(filepath.Join(build.Default.GOROOT, dir), func(path string, _ fs.DirEntry, err error) error {
			if err != nil || !slices.Contains([]string{".go", ".go2", ".golden", ".input", ".src"}, filepath.Ext(path)) {
				return nil // what cannot be read is not there
			}

			if text, err := os.ReadFile(path); err == nil {
				name, _ := filepath.Rel(build.Default.GOROOT, path)
				files[filepath.ToSlash(name)] = string(text)
			}

			return nil
		})
	}

	return files
}

// startAlike are the rules that can report the same twice at one place, with the reason.
var startAlike = map[string]string{
	"no-bool-literal-compare": "all the comparisons of a chain start where it does",
}

// partOfMessage is one of the texts of a message that come from the code, which can have any blanks.
var partOfMessage = regexp.MustCompile("[^\x1f]+")

// declaresTwice reports whether a block of a file declares a name twice. Rules then have two of what they report.
func declaresTwice(src string) bool {
	_, err := parser.ParseFile(token.NewFileSet(), "", src, parser.DeclarationErrors)
	return err != nil
}

// checkIssues checks what is true of the issues of any package.
func checkIssues(tb testing.TB, issues []rules.Issue, src map[string]string) {
	tb.Helper()

	lines := map[string][]string{}
	for name, text := range src {
		lines[name] = strings.Split(text, "\n")
	}

	seen := map[string]bool{}

	for i, issue := range issues {
		message := rules.FormatMessage(issue)
		text := fmt.Sprintf("%s:%d:%d-%d: %s: %s", baseName(issue.Path), issue.Line, issue.Column, issue.EndColumn, rules.GetRuleName(issue.ID), message)

		if seen[text] && startAlike[rules.GetRuleName(issue.ID)] == "" && !declaresTwice(src[baseName(issue.Path)]) {
			tb.Errorf("twice: %s", text)
		}

		seen[text] = true

		of := lines[baseName(issue.Path)]
		if issue.Line < 1 || int(issue.Line) > len(of) {
			tb.Errorf("no such line of %d: %s", len(of), text)
			continue
		}

		line := of[issue.Line-1]
		if issue.ID == rules.ParseErrorID {
			continue // the parser has the end of a file in a column that its last line does not have
		}

		if issue.Column < 1 || int(issue.Column) > len(line)+1 || issue.EndColumn > 0 && (issue.EndColumn <= issue.Column || int(issue.EndColumn) > len(line)+1) {
			tb.Errorf("no such columns in %q: %s", line, text)
		}

		if strings.ContainsAny(message, "\n\r\x1f") {
			tb.Errorf("not one line: %q", text)
		}

		issue.ArgStr1 = partOfMessage.ReplaceAllString(issue.ArgStr1, "x")
		hasEmpty := strings.Contains(line, `""`) || strings.Contains(line, "``")
		if words := rules.FormatMessage(issue); strings.Contains(words, ` ""`) && !hasEmpty || strings.Contains(words, "  ") ||
			strings.TrimSpace(words) != words {
			tb.Errorf("a part of the message is empty: %q", text)
		}

		if i > 0 && issues[i-1].Path == issue.Path && (issues[i-1].Line > issue.Line || issues[i-1].Line == issue.Line && issues[i-1].Column > issue.Column) {
			tb.Errorf("not in order: %s", text)
		}
	}
}

// The files that Go is tested with have every form of its syntax, and much of what is almost Go.
func TestTheTestFilesOfGo(t *testing.T) {
	t.Parallel()

	files := goTestFiles(t)
	if len(files) == 0 {
		t.Skip("this Go has no test files")
	}

	l := New(everyRule(t), Options{})

	for _, name := range sampled(slices.Sorted(maps.Keys(files))) {
		t.Run(name, func(t *testing.T) {
			src := map[string]string{"x.go": files[name]}
			checkIssues(t, lint(t, l, src), src)
		})
	}
}
