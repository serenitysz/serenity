package check

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/changes"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

// The summary says what the run found, and which command does more.
func TestFooter(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		again, want string
		report      report
	}{
		{
			"serenity check", "fail  1 issue found (1 warning)\n",
			report{counts: counts{total: 1, warnings: 1, failing: 1}},
		},
		{
			"serenity check ./...", "fail  6 issues found (2 errors, 1 warning, and 3 info\n      diagnostics)\n\n" +
				"  fix      serenity check ./... --write • 2 issues\n",
			report{counts: counts{total: 6, errors: 2, warnings: 1, infos: 3, failing: 3, fixables: 2}},
		},
		{
			"serenity check", "fail  3 issues found (3 warnings)\n\n" +
				"  fix      serenity check --write • 1 issue\n  unsafe   serenity check --write --unsafe • 2 more\n",
			report{counts: counts{total: 3, warnings: 3, failing: 3, fixables: 1, unsafeFixables: 2}},
		},
		{
			"serenity check -w", "fail  3 issues found (3 warnings), 2 fixed\n\n  unsafe   serenity check -w --unsafe • 1 issue\n",
			report{writeMode: true, counts: counts{total: 3, warnings: 3, failing: 1, fixed: 2, unsafeFixables: 1}},
		},
		{
			"serenity check -w", "done  2 issues found (2 warnings), 2 fixed\n",
			report{writeMode: true, counts: counts{total: 2, warnings: 2, fixed: 2}},
		},
		{
			"serenity check --max-issues 1 a.go", "warn  1 issue found (1 info diagnostic)\n\n" +
				"  all      serenity check a.go --max-issues 0 • stopped at 1\n",
			report{limitReached: true, suppressed: 6, counts: counts{total: 1, infos: 1}},
		},
		{
			"serenity check", "warn  1 issue found (1 info diagnostic; 6 suppressed)\n",
			report{suppressed: 6, counts: counts{total: 1, infos: 1}},
		},
		{
			"serenity check --staged", "fail  1 new issue found in staged files (1 warning)\n\n" +
				"  fix      serenity check --since HEAD --write • 1 issue\n",
			report{changes: &changes.Set{Staged: true}, counts: counts{total: 1, warnings: 1, failing: 1, fixables: 1}},
		},
	} {
		var out strings.Builder

		c.report.again = c.again

		if err := c.report.result(false); err == nil {
			c.report.writeFooter(render.ScreenOn(&out, nil))
		} else if exception.Write(&out, err, false); !errors.Is(err, exception.ErrIssues) {
			t.Errorf("%s: got the error %v", c.again, err)
		}

		exception.Write(&out, c.report.result(true), false) // of a machine format: quiet

		if got := out.String(); got != c.want {
			t.Errorf("got\n%s\nwant\n%s", got, c.want)
		}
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
		ID:       rules.UseContextFirstID,
		Path:     path,
		Line:     2,
		Column:   13,
		Severity: rules.SeverityWarn,
	}, `parameter "ctx" in function "handle" has type context.Context and must be the first parameter`))

	want := "Warn • use-context-first (7)\n" +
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
		ID:       rules.NoRedundantImportAliasID,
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
		ID:       rules.UseContextFirstID,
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
