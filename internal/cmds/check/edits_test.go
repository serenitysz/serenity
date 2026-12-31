package check

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

func TestMachineFixEdits(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	const src = "package p\n// 测é🙂!\r\nvar x = 1\n"
	writeFile(t, path, src)

	// The edit of the import or comment can follow the edit of the code in the chain.
	last := &rules.Edit{Start: uint32(len(src)), End: uint32(len(src)), Text: "// end\n"}
	fix := last.Then(&rules.Edit{Start: 22, End: 25, Text: "\"\n"})
	issue := rules.Issue{Path: path, Line: 2, Column: 13, ID: rules.UseIncDecID, Flags: rules.IssueFixableFlag, Fix: fix}
	issues := []rules.Issue{issue}
	out := writeReport(t, dir, formatJSON, slices.Chunk(issues, 1))

	type position struct{ Line, Column, Offset int }
	type edit struct {
		Start, End position
		Text       string
	}
	var doc struct{ Diagnostics []struct{ Edits []edit } }
	want := []edit{
		{position{2, 13, 22}, position{3, 1, 25}, "\"\n"},
		{position{4, 1, len(src)}, position{4, 1, len(src)}, "// end\n"},
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || len(doc.Diagnostics) != 1 || !slices.Equal(doc.Diagnostics[0].Edits, want) {
		t.Errorf("want byte positions in source order, got %s (%v)", out, err)
	}

	out = writeReport(t, dir, formatSARIF, slices.Chunk(issues, 1))
	if !json.Valid([]byte(out)) || !strings.Contains(out, `"fixes":[{"artifactChanges":[{"artifactLocation":`) ||
		!strings.Contains(out, `"deletedRegion":{"startLine":2,"startColumn":8,"endLine":3,"endColumn":1}`) ||
		!strings.Contains(out, `"insertedContent":{"text":"\"\n"}`) || strings.Count(out, `"deletedRegion"`) != 2 {
		t.Errorf("want both replacements in one SARIF fix, in UTF-16 columns: %s", out)
	}
}

func TestPrettyFixEdits(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	const src = "package p\nvar a = 1\nvar b = 2\n"
	writeFile(t, path, src)
	fix := (&rules.Edit{Start: 14, End: 15, Text: "x"}).Then(&rules.Edit{Start: 18, End: 29, Text: "2\nvar y = 3"})
	issue := rules.Issue{Path: path, Line: 2, Column: 5, ID: rules.UseIncDecID, Flags: rules.IssueUnsafeFixableFlag, Fix: fix}
	out := writeReport(t, dir, formatPretty, slices.Chunk([]rules.Issue{issue}, 1))

	_, after, ok := strings.Cut(out, "Hint:")
	if !ok || !strings.Contains(after, "Fix, with --unsafe:\n- 2 │ var a = 1\n- 3 │ var b = 2\n+ 2 │ var x = 2\n+ 3 │ var y = 3\n") {
		t.Errorf("want a single preview of the whole unsafe fix under the hint: %s", out)
	}
}

func TestPreviewInsertAndRemove(t *testing.T) {
	t.Parallel()

	const src = "package p\n\nvar a = 1\nvar b = 2\n"
	path := filepath.Join(t.TempDir(), "a.go")
	writeFile(t, path, src)
	r := newIssueRenderer(new(sourceFiles), filepath.Dir(path), true)
	fix := (&rules.Edit{Start: 9, End: 9, Text: "\n\nimport \"fmt\""}).Then(&rules.Edit{Start: 11, End: 21})
	issue := rules.Issue{Path: path, Flags: rules.IssueFixableFlag, Fix: fix}
	edits := r.sources.fixEdits(&issue)
	got := string(r.appendPreview(nil, edits, false))
	if want := "Fix:\n+ 2 │ \n+ 3 │ import \"fmt\"\n- 3 │ var a = 1\n\n"; got != want {
		t.Errorf("want changed lines only %q, got %q", want, got)
	}
}

func TestPreviewLongLines(t *testing.T) {
	t.Parallel()

	r := newIssueRenderer(new(sourceFiles), "", true)
	prefix := strings.Repeat("界", rawWindowBytes)
	text := prefix + "target" + prefix + "\n" + strings.Repeat("more\n", 20)
	got := string(r.previewLines(nil, text, previewStart{1, len(prefix) + 1}, '+'))
	if !strings.Contains(got, "target") || strings.Count(got, "\n") > 6 || !strings.HasSuffix(got, ellipsis+"\n") {
		t.Errorf("want a short preview around the edit, got %q", got)
	}
}
