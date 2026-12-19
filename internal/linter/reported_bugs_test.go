package linter

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

type lintRun struct {
	issues []rules.Issue
	src    string // the file after the run
}

func lintFile(t *testing.T, src string, group rules.LinterRulesGroup, write, unsafe bool) lintRun {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	path := filepath.Join(dir, "sample.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{Use: true, Rules: group, Issues: &rules.LinterIssuesOptions{}},
	}

	issues, err := New(write, unsafe, cfg, 0, 0).ProcessPath(path)
	if err != nil {
		t.Fatalf("ProcessPath: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}

	if _, err := parser.ParseFile(token.NewFileSet(), path, data, 0); err != nil {
		t.Fatalf("the run left a file that does not parse: %v\n%s", err, data)
	}

	return lintRun{issues: issues, src: string(data)}
}

func messages(issues []rules.Issue, id uint16) []string {
	var out []string

	for _, issue := range issues {
		if issue.ID == id {
			out = append(out, rules.FormatMessage(issue))
		}
	}

	return out
}

func errorRules(notWrapped, stringFormat bool) rules.LinterRulesGroup {
	group := &rules.ErrorHandlingRulesGroup{Use: true}
	if notWrapped {
		group.ErrorNotWrapped = &rules.LinterBaseRule{Severity: "warn"}
	}
	if stringFormat {
		group.ErrorStringFormat = &rules.LinterBaseRule{Severity: "warn"}
	}

	return rules.LinterRulesGroup{Errors: group}
}

// A suppression on the line above used to hide the issue and still be reported as unused,
// and --write fixed suppressed issues anyway.
func TestSuppressionsCoverTheNextLineAndStopFixes(t *testing.T) {
	src := `package sample

func F(x int) int {
	// @serenity-ignore prefer-inc-dec
	x += 1
	x -= 1 // @serenity-ignore prefer-inc-dec
	_ = x
	x += 1
	return x
}
`
	group := rules.LinterRulesGroup{Style: &rules.StyleRulesGroup{Use: true, PreferIncDec: &rules.LinterBaseRule{Severity: "warn"}}}

	for _, write := range []bool{false, true} {
		run := lintFile(t, src, group, write, false)

		if unused := messages(run.issues, rules.UnusedSuppressionID); len(unused) != 0 {
			t.Fatalf("write=%v: suppressions reported as unused: %q", write, unused)
		}

		if got := messages(run.issues, rules.PreferIncDecID); len(got) != 1 {
			t.Fatalf("write=%v: expected only the unsuppressed line, got %q", write, got)
		}

		if write {
			want := strings.Replace(src, "x += 1\n\treturn", "x++\n\treturn", 1)
			if run.src != want {
				t.Fatalf("--write touched suppressed lines:\n%s", run.src)
			}
		}
	}
}

func fixStateName(issue rules.Issue) string {
	switch {
	case issue.RequiresUnsafeFix():
		return "unsafe"
	case issue.IsFixable():
		return "safe"
	default:
		return "none"
	}
}
