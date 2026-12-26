package check

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

func TestIssueSummaryErrIncludesAllSeverityCounts(t *testing.T) {
	t.Parallel()

	summary := testReport(2, 1, 3)
	summary.fixables = 2

	err := summary.result(false)
	if !errors.Is(err, exception.ErrIssues) {
		t.Fatalf("expected command error, got %v", err)
	}

	if got := exception.Message(err); got != "6 issues found (2 errors, 1 warning, and 3 info diagnostics), 2 issues are fixable. Use --write to apply automatic fixes." {
		t.Fatalf("unexpected summary message: %q", got)
	}
}

func TestIssueSummaryErrHandlesWarningsOnly(t *testing.T) {
	t.Parallel()

	summary := testReport(0, 1, 0)

	err := summary.result(false)
	if !errors.Is(err, exception.ErrIssues) {
		t.Fatalf("expected command error, got %v", err)
	}

	if got := exception.Message(err); got != "1 issue found (1 warning)" {
		t.Fatalf("unexpected warnings-only summary: %q", got)
	}
}

func TestIssueRendererWritesBiomeStyleBlock(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.go")

	if err := os.WriteFile(path, []byte("package sample\nfunc handle(ctx int) {}\n"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	render.SetNoColor(true)
	defer render.SetNoColor(false)

	r := newIssueRenderer(new(sourceFiles), dir, true)
	got := string(r.appendIssue(nil, &rules.Issue{
		ID:       rules.UseContextInFirstParamID,
		Path:     path,
		Line:     2,
		Column:   13,
		Severity: rules.SeverityWarn,
	}, `parameter "ctx" in function "handle" has type context.Context and must be the first parameter`))

	want := "Warn • context-first-param (7)\n" +
		"sample.go:2:13\n\n" +
		"  1 │ package sample\n" +
		"> 2 │ func handle(ctx int) {}\n" +
		"    │             ^\n\n" +
		"Hint:\n" +
		"  parameter \"ctx\" in function \"handle\" has type context.Context and must be the first parameter\n\n" +
		"──────────────────\n"

	if got != want {
		t.Fatalf("unexpected rendered issue block:\n%s", got)
	}
}

func TestIssueRendererMarksFixableIssues(t *testing.T) {
	render.SetNoColor(true)
	defer render.SetNoColor(false)

	r := newIssueRenderer(new(sourceFiles), "", true)
	got := string(r.appendIssue(nil, &rules.Issue{
		ID:       rules.RedundantImportAliasID,
		Path:     "sample.go",
		Line:     4,
		Column:   2,
		Flags:    rules.IssueFixableFlag,
		Severity: rules.SeverityWarn,
	}, `import alias "fmt" is redundant for package "fmt"`))

	if !strings.Contains(got, "[fixable]") {
		t.Fatalf("expected fixable marker in output, got %q", got)
	}
}

func TestIssueRendererMarksUnsafeFixableIssues(t *testing.T) {
	render.SetNoColor(true)
	defer render.SetNoColor(false)

	r := newIssueRenderer(new(sourceFiles), "", true)
	got := string(r.appendIssue(nil, &rules.Issue{
		ID:       rules.UseContextInFirstParamID,
		Path:     "sample.go",
		Line:     4,
		Column:   2,
		Flags:    rules.IssueUnsafeFixableFlag,
		Severity: rules.SeverityWarn,
	}, `parameter "ctx" in function "handle" has type context.Context and must be the first parameter`))

	if !strings.Contains(got, "[unsafe fix]") {
		t.Fatalf("expected unsafe fix marker in output, got %q", got)
	}
}

func TestIssueRendererHighlightsLongLineOverflow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.go")
	line := "var sentence = \"" + strings.Repeat("a", 120) + "\"\n"

	if err := os.WriteFile(path, []byte("package sample\n"+line), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	render.SetNoColor(true)
	defer render.SetNoColor(false)

	r := newIssueRenderer(new(sourceFiles), dir, true)
	got := string(r.appendIssue(nil, &rules.Issue{
		ID:        rules.MaxLineLengthID,
		Path:      path,
		Line:      2,
		Column:    101,
		EndColumn: 139,
		ArgInt1:   100,
		ArgInt2:   138,
		Severity:  rules.SeverityWarn,
	}, `line has 138 characters; limit is 100`))

	if !strings.Contains(got, "^^^^^^^^^^^^…") {
		t.Fatalf("expected overflow highlight marker, got %q", got)
	}

	if !strings.Contains(got, "…") {
		t.Fatalf("expected cropped long line to include ellipsis, got %q", got)
	}
}

func TestSummaryErrorWritesFooterWithoutCommandPrefix(t *testing.T) {
	summary := testReport(1, 0, 0)
	summary.fixables = 1

	err := summary.result(false)

	var buf bytes.Buffer

	render.SetNoColor(true)
	defer render.SetNoColor(false)

	exception.Write(&buf, err, true)

	if got := buf.String(); got != "1 issue found (1 error), 1 issue is fixable. Use --write to apply automatic fixes.\n" {
		t.Fatalf("unexpected summary rendering: %q", got)
	}
}

func TestSummaryErrorMentionsUnsafeFixes(t *testing.T) {
	summary := testReport(0, 1, 0)
	summary.unsafeFixables = 1

	err := summary.result(false)
	if !errors.Is(err, exception.ErrIssues) {
		t.Fatalf("expected command error, got %v", err)
	}

	if got := exception.Message(err); got != "1 issue found (1 warning), 1 issue requires --write --unsafe to apply automatic fixes" {
		t.Fatalf("unexpected unsafe summary message: %q", got)
	}
}

// testReport builds a report of errors, warnings and infos unfixed issues.
func testReport(errs, warnings, infos int) *report {
	return &report{counts: counts{
		total: errs + warnings + infos, errors: errs, warnings: warnings, infos: infos, failing: errs + warnings + infos,
	}}
}

func TestJoinSummaryPartsReadsAsAnEnglishList(t *testing.T) {
	for parts, want := range map[string]string{
		"":      "",
		"a":     "a",
		"a|b":   "a and b",
		"a|b|c": "a, b, and c",
	} {
		var list []string
		if parts != "" {
			list = strings.Split(parts, "|")
		}

		if got := joinSummaryParts(list); got != want {
			t.Errorf("joinSummaryParts(%q) = %q, want %q", list, got, want)
		}
	}
}
