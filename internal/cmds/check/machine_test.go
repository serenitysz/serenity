package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

func TestParseOutputs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		values  []string
		want    []outputSpec
		wantErr string
	}{
		{name: "default", want: []outputSpec{{format: formatPretty}}},
		{name: "single", values: []string{"json"}, want: []outputSpec{{format: formatJSON}}},
		{name: "case and spaces", values: []string{" JSON "}, want: []outputSpec{{format: formatJSON}}},
		{
			name:   "comma list with file",
			values: []string{"github,sarif=out.sarif"},
			want:   []outputSpec{{format: formatGitHub}, {format: formatSARIF, path: "out.sarif"}},
		},
		{
			name:   "pretty on stderr next to json on stdout",
			values: []string{"pretty", "json"},
			want:   []outputSpec{{format: formatPretty}, {format: formatJSON}},
		},
		{name: "unknown", values: []string{"yaml"}, wantErr: `unknown output format "yaml"`},
		{name: "empty path", values: []string{"json="}, wantErr: "empty file path"},
		{name: "two on stdout", values: []string{"json", "concise"}, wantErr: "both write to stdout"},
		{name: "same file", values: []string{"json=a", "sarif=a"}, wantErr: "same file"},
		{name: "pretty twice", values: []string{"pretty", "pretty"}, wantErr: "requested twice"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseOutputs(tt.values, "--format")

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("expected error containing %q, got %v", tt.wantErr, err)
				}

				if exception.ExitCode(err) != exception.ExitUsage {
					t.Fatalf("expected usage exit code, got %d", exception.ExitCode(err))
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(got) != len(tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}

			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("got %+v, want %+v", got, tt.want)
				}
			}
		})
	}
}

func TestAppendJSONStringMatchesEncodingJSON(t *testing.T) {
	t.Parallel()

	inputs := []string{
		"",
		"plain",
		`quote " and backslash \`,
		"tab\tnewline\ncarriage\r",
		"control \x00 \x01 \x1f",
		"ação ✓ 😀",
		"invalid \xff utf8",
		"separators \u2028 \u2029",
		"<html> & stays",
	}

	for _, in := range inputs {
		got := appendJSONString(nil, in)

		var decoded string
		if err := json.Unmarshal(got, &decoded); err != nil {
			t.Fatalf("invalid JSON for %q: %s: %v", in, got, err)
		}

		want, _ := json.Marshal(in)
		var wantDecoded string
		_ = json.Unmarshal(want, &wantDecoded)

		if decoded != wantDecoded {
			t.Fatalf("round trip of %q: got %q, want %q", in, decoded, wantDecoded)
		}
	}
}

func sampleReport(t *testing.T) *report {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	src := "package a\n\ts := \"ação\"; x := 42\nfunc f() {}\n"

	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	issues := []rules.Issue{
		{ID: rules.EmptyBlockID, Path: path, Line: 3, Column: 10, Severity: rules.SeverityInfo},
		{ID: rules.NoMagicNumbersID, Path: path, Line: 2, Column: 24, Severity: rules.SeverityWarn, ArgStr1: "42"},
		{ID: rules.RedundantImportAliasID, Path: path, Line: 1, Column: 1, Severity: rules.SeverityWarn, Flags: rules.IssueFixableFlag | rules.IssueFixedFlags},
		{ID: rules.ErrorNotWrappedID, Path: path, Line: 2, Column: 2, Severity: rules.SeverityError, Flags: rules.IssueFixableFlag},
	}

	rep := newReport(issues, rules.FailOnWarn, 0, 4)
	rep.cwd = dir
	rep.base = dir

	return rep
}

func TestReportSortsAndCounts(t *testing.T) {
	t.Parallel()

	rep := sampleReport(t)

	var lines []uint32
	for _, issue := range rep.issues {
		lines = append(lines, issue.Line)
	}

	if want := []uint32{1, 2, 2, 3}; !equalUint32(lines, want) {
		t.Fatalf("issues not sorted by line: %v", lines)
	}

	if rep.issues[1].Column != 2 || rep.issues[2].Column != 24 {
		t.Fatalf("issues on one line not sorted by column: %+v", rep.issues[1:3])
	}

	if rep.errors != 1 || rep.warnings != 2 || rep.infos != 1 || rep.fixed != 1 || rep.fixables != 1 {
		t.Fatalf("unexpected counts: %+v", rep)
	}

	// The fixed warning and the info do not fail with fail-on warn; the error and warning do.
	if rep.failing != 2 {
		t.Fatalf("expected 2 failing issues, got %d", rep.failing)
	}
}

func TestFailOnThresholds(t *testing.T) {
	t.Parallel()

	only := func(sev rules.Severity, flags uint8) []rules.Issue {
		return []rules.Issue{{ID: rules.EmptyBlockID, Severity: sev, Flags: flags}}
	}

	cases := []struct {
		issues []rules.Issue
		failOn rules.FailOn
		fail   bool
	}{
		{only(rules.SeverityInfo, 0), rules.FailOnWarn, false},
		{only(rules.SeverityInfo, 0), rules.FailOnInfo, true},
		{only(rules.SeverityWarn, 0), rules.FailOnWarn, true},
		{only(rules.SeverityWarn, 0), rules.FailOnError, false},
		{only(rules.SeverityError, 0), rules.FailOnNever, false},
		{only(rules.SeverityError, rules.IssueFixableFlag|rules.IssueFixedFlags), rules.FailOnInfo, false},
	}

	for i, c := range cases {
		rep := newReport(c.issues, c.failOn, 0, 4)
		err := rep.result(true)

		if got := err != nil; got != c.fail {
			t.Fatalf("case %d: fail = %v, want %v", i, got, c.fail)
		}

		if err != nil && exception.ExitCode(err) != exception.ExitIssues {
			t.Fatalf("case %d: exit code %d, want 1", i, exception.ExitCode(err))
		}
	}
}

func TestWriteJSONDocument(t *testing.T) {
	t.Parallel()

	rep := sampleReport(t)

	var buf bytes.Buffer
	if err := writeJSON(&buf, rep); err != nil {
		t.Fatalf("writeJSON: %v", err)
	}

	var doc struct {
		Version int `json:"version"`
		Summary struct {
			Total   int    `json:"total"`
			Fixed   int    `json:"fixed"`
			FailOn  string `json:"failOn"`
			Failed  bool   `json:"failed"`
			Limited bool   `json:"limitReached"`
		} `json:"summary"`
		Diagnostics []struct {
			Rule     string `json:"rule"`
			ID       int    `json:"id"`
			Severity string `json:"severity"`
			Path     string `json:"path"`
			Line     int    `json:"line"`
			Column   int    `json:"column"`
			Message  string `json:"message"`
			Fix      string `json:"fix"`
			Docs     string `json:"docs"`
			Source   string `json:"source"`
		} `json:"diagnostics"`
	}

	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
	}

	if doc.Version != jsonSchemaVersion || doc.Summary.Total != 4 || doc.Summary.Fixed != 1 ||
		doc.Summary.FailOn != "warn" || !doc.Summary.Failed || doc.Summary.Limited {
		t.Fatalf("unexpected summary: %+v", doc)
	}

	if len(doc.Diagnostics) != 4 {
		t.Fatalf("expected 4 diagnostics, got %d", len(doc.Diagnostics))
	}

	d := doc.Diagnostics[2]
	if d.Rule != "no-magic-numbers" || d.Severity != "warn" || d.Path != "a.go" || d.Line != 2 || d.Column != 24 {
		t.Fatalf("unexpected diagnostic: %+v", d)
	}

	if d.Source != "\ts := \"ação\"; x := 42" || d.Fix != "none" || !strings.HasSuffix(d.Docs, "/docs/rules/no-magic-numbers") {
		t.Fatalf("unexpected diagnostic details: %+v", d)
	}

	if doc.Diagnostics[0].Fix != "fixed" || doc.Diagnostics[1].Fix != "safe" {
		t.Fatalf("unexpected fix states: %+v", doc.Diagnostics[:2])
	}
}

func TestWriteJSONOmitsHugeSource(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "big.go")
	if err := os.WriteFile(path, []byte("package big\nvar t = []int{"+strings.Repeat("1, ", 2000)+"}\n"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	rep := newReport([]rules.Issue{{ID: rules.NoMagicNumbersID, Path: path, Line: 2, Column: 16}}, rules.FailOnWarn, 0, 4)

	var buf bytes.Buffer
	if err := writeJSON(&buf, rep); err != nil {
		t.Fatalf("writeJSON: %v", err)
	}

	if strings.Contains(buf.String(), `"source"`) {
		t.Fatalf("expected source to be omitted for a %d-byte line", 6000)
	}
}

func TestWriteSARIFDocument(t *testing.T) {
	t.Parallel()

	rep := sampleReport(t)

	var buf bytes.Buffer
	if err := writeSARIF(&buf, rep); err != nil {
		t.Fatalf("writeSARIF: %v", err)
	}

	var doc struct {
		Version string `json:"version"`
		Runs    []struct {
			ColumnKind string `json:"columnKind"`
			Tool       struct {
				Driver struct {
					Name  string `json:"name"`
					Rules []struct {
						ID string `json:"id"`
					} `json:"rules"`
				} `json:"driver"`
			} `json:"tool"`
			Results []struct {
				RuleID    string `json:"ruleId"`
				RuleIndex int    `json:"ruleIndex"`
				Level     string `json:"level"`
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct {
							URI       string `json:"uri"`
							URIBaseID string `json:"uriBaseId"`
						} `json:"artifactLocation"`
						Region struct {
							StartLine   int `json:"startLine"`
							StartColumn int `json:"startColumn"`
						} `json:"region"`
					} `json:"physicalLocation"`
				} `json:"locations"`
			} `json:"results"`
			Invocations []struct {
				ExecutionSuccessful bool `json:"executionSuccessful"`
			} `json:"invocations"`
		} `json:"runs"`
	}

	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("invalid SARIF JSON: %v\n%s", err, buf.String())
	}

	run := doc.Runs[0]
	if doc.Version != "2.1.0" || run.ColumnKind != "utf16CodeUnits" || run.Tool.Driver.Name != "serenity" {
		t.Fatalf("unexpected SARIF header: %+v", doc)
	}

	// The fixed issue is left out.
	if len(run.Results) != 3 || len(run.Tool.Driver.Rules) != 3 {
		t.Fatalf("expected 3 results and 3 rules, got %d and %d", len(run.Results), len(run.Tool.Driver.Rules))
	}

	for _, res := range run.Results {
		if run.Tool.Driver.Rules[res.RuleIndex].ID != res.RuleID {
			t.Fatalf("ruleIndex %d does not point at %q", res.RuleIndex, res.RuleID)
		}

		loc := res.Locations[0].PhysicalLocation
		if loc.ArtifactLocation.URI != "a.go" || loc.ArtifactLocation.URIBaseID != "%SRCROOT%" {
			t.Fatalf("unexpected artifact location: %+v", loc.ArtifactLocation)
		}
	}

	// "ação" holds two 2-byte runes, so byte column 24 is UTF-16 column 22.
	magic := run.Results[1]
	if magic.RuleID != "no-magic-numbers" || magic.Level != "warning" || magic.Locations[0].PhysicalLocation.Region.StartColumn != 22 {
		t.Fatalf("unexpected magic number result: %+v", magic)
	}

	if !run.Invocations[0].ExecutionSuccessful {
		t.Fatalf("expected a successful invocation")
	}
}

func TestErrorDocuments(t *testing.T) {
	t.Parallel()

	err := exception.WithHint(exception.ConfigError("config file %q does not exist", "x.json"), "run serenity init")

	var jsonBuf bytes.Buffer
	if werr := writeJSONError(&jsonBuf, err); werr != nil {
		t.Fatalf("writeJSONError: %v", werr)
	}

	var doc struct {
		Version int `json:"version"`
		Error   struct {
			Kind    string `json:"kind"`
			Message string `json:"message"`
			Hint    string `json:"hint"`
		} `json:"error"`
	}

	if uerr := json.Unmarshal(jsonBuf.Bytes(), &doc); uerr != nil {
		t.Fatalf("invalid JSON: %v", uerr)
	}

	if doc.Error.Kind != "config" || doc.Error.Message != `config file "x.json" does not exist` || doc.Error.Hint != "run serenity init" {
		t.Fatalf("unexpected error document: %+v", doc)
	}

	var sarifBuf bytes.Buffer
	if werr := writeSARIFError(&sarifBuf, err, "/repo"); werr != nil {
		t.Fatalf("writeSARIFError: %v", werr)
	}

	var sarif map[string]any
	if uerr := json.Unmarshal(sarifBuf.Bytes(), &sarif); uerr != nil {
		t.Fatalf("invalid SARIF: %v\n%s", uerr, sarifBuf.String())
	}

	if !strings.Contains(sarifBuf.String(), `"executionSuccessful":false`) {
		t.Fatalf("expected a failed invocation: %s", sarifBuf.String())
	}
}

func TestWriteConciseAndGitHub(t *testing.T) {
	t.Parallel()

	rep := sampleReport(t)

	var concise bytes.Buffer
	if err := writeConcise(&concise, rep); err != nil {
		t.Fatalf("writeConcise: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(concise.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 concise lines (fixed issue left out), got %q", concise.String())
	}

	if want := "a.go:2:2: error error-not-wrapped: "; !strings.HasPrefix(lines[0], want) || !strings.HasSuffix(lines[0], " [fixable]") {
		t.Fatalf("unexpected concise line: %q", lines[0])
	}

	var gh bytes.Buffer
	if err := writeGitHub(&gh, rep); err != nil {
		t.Fatalf("writeGitHub: %v", err)
	}

	first := strings.SplitN(gh.String(), "\n", 2)[0]
	if !strings.HasPrefix(first, "::error file=a.go,line=2,col=2,title=serenity%3A error-not-wrapped::") {
		t.Fatalf("unexpected annotation: %q", first)
	}

	if !strings.Contains(gh.String(), "::notice file=a.go,line=3") {
		t.Fatalf("expected info to become a notice: %q", gh.String())
	}

	if got := string(appendGitHubData(nil, "50% done\nnext")); got != "50%25 done%0Anext" {
		t.Fatalf("unexpected data escaping: %q", got)
	}

	if got := string(appendGitHubProperty(nil, "a:b,c")); got != "a%3Ab%2Cc" {
		t.Fatalf("unexpected property escaping: %q", got)
	}
}

func TestPrettyRendersHugeLinesInBoundedTime(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "table.go")
	line := "var t = []int{" + strings.Repeat("12345, ", 80_000) + "}"

	if err := os.WriteFile(path, []byte("package table\n"+line+"\n"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	issues := make([]rules.Issue, 0, 2000)
	for i := range 2000 {
		issues = append(issues, rules.Issue{
			ID: rules.NoMagicNumbersID, Path: path, Line: 2, Column: uint32(15 + i*7*40), Severity: rules.SeverityWarn,
		})
	}

	var buf bytes.Buffer
	r := newIssueRenderer(&buf, dir, newSourceFiles(), true)

	start := time.Now()
	if err := r.writeAll(newReport(issues, rules.DefaultFailOn, 0, 4)); err != nil {
		t.Fatalf("writeAll: %v", err)
	}

	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("rendering 2000 issues on a 560 KB line took %v", elapsed)
	}

	block := strings.SplitN(buf.String(), issueSeparator, 3)[1]
	if !strings.Contains(block, "…") || !strings.Contains(block, "^") {
		t.Fatalf("expected a cropped frame with a caret:\n%s", block)
	}

	for _, l := range strings.Split(block, "\n") {
		if len([]rune(l)) > frameMaxWidth+16 {
			t.Fatalf("frame line is %d runes wide: %q", len([]rune(l)), l)
		}
	}
}

func TestDisplayColumnCountsBytes(t *testing.T) {
	t.Parallel()

	// Byte column 8 is the "x" after "ação " (a, ç=2 bytes, ã=2 bytes, o, space).
	if got := displayColumn("ação x", 8); got != 6 {
		t.Fatalf("displayColumn = %d, want 6", got)
	}

	if got := displayColumn("\tx", 2); got != 5 {
		t.Fatalf("displayColumn with tab = %d, want 5", got)
	}
}

func TestResolveFailOn(t *testing.T) {
	t.Parallel()

	cfg := &rules.LinterOptions{}
	cfg.Linter.FailOn = "error"

	if got, err := resolveFailOn("", cfg); err != nil || got != rules.FailOnError {
		t.Fatalf("config value: got %v, %v", got, err)
	}

	if got, err := resolveFailOn("never", cfg); err != nil || got != rules.FailOnNever {
		t.Fatalf("flag overrides config: got %v, %v", got, err)
	}

	if got, err := resolveFailOn("", &rules.LinterOptions{}); err != nil || got != rules.DefaultFailOn {
		t.Fatalf("default: got %v, %v", got, err)
	}

	if _, err := resolveFailOn("loud", cfg); !errors.Is(err, exception.ErrCommand) {
		t.Fatalf("bad flag should be a usage error, got %v", err)
	}

	cfg.Linter.FailOn = "loud"
	if _, err := resolveFailOn("", cfg); !errors.Is(err, exception.ErrConfig) {
		t.Fatalf("bad config should be a config error, got %v", err)
	}
}

func equalUint32(a, b []uint32) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

// Every format writes the same bytes on one worker and on many, across chunk boundaries and
// with fixed issues, which some formats leave out, at the start of the list.
func TestFormatsDoNotDependOnWorkers(t *testing.T) {
	dir := t.TempDir()
	issues := make([]rules.Issue, 0, 5*issuesPerChunk+7)

	for f := range 9 {
		path := filepath.Join(dir, fmt.Sprintf("f%d.go", f))
		if err := os.WriteFile(path, []byte(strings.Repeat("var é = 42 // \"x\"\n", 700)), 0o644); err != nil {
			t.Fatal(err)
		}

		for line := range 600 {
			issues = append(issues, rules.Issue{
				ID: rules.NoMagicNumbersID, Path: path, Line: uint32(line + 1), Column: 10, Severity: rules.SeverityWarn,
			})
		}
	}

	for i := range 3 {
		issues[i].Flags = rules.IssueFixableFlag | rules.IssueFixedFlags
	}

	for _, format := range []outputFormat{formatPretty, formatConcise, formatJSON, formatSARIF, formatGitHub} {
		var want []byte

		for _, workers := range []int{1, 2, 16} {
			rep := newReport(slices.Clone(issues), rules.DefaultFailOn, 0, 4)
			rep.workers = workers

			var buf bytes.Buffer
			if err := writeFormat(rep, &output{w: &buf, spec: outputSpec{format: format, path: "report"}}); err != nil {
				t.Fatal(err)
			}

			if want == nil {
				want = buf.Bytes()
			} else if !bytes.Equal(want, buf.Bytes()) {
				t.Fatalf("%v: %d workers wrote other bytes than one", format, workers)
			}
		}

		if format == formatJSON || format == formatSARIF {
			var doc any
			if err := json.Unmarshal(want, &doc); err != nil {
				t.Fatalf("%v: %v", format, err)
			}
		}
	}
}
