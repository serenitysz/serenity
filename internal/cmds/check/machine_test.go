package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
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

// writeReport writes chunks of issues, which are in output order, in one format.
func writeReport(t testing.TB, dir string, f outputFormat, chunks iter.Seq[[]rules.Issue]) string {
	t.Helper()

	rep := &report{cwd: dir, base: dir, failOn: rules.FailOnWarn}

	var buf bytes.Buffer
	docs := newDocuments(rep, []*output{{w: &buf, spec: outputSpec{format: f, path: "report"}}})

	for part := range chunks {
		if err := docs.newRenderer()(part, nil)(); err != nil {
			t.Fatal(err)
		}
	}

	if err := docs.close(); err != nil {
		t.Fatal(err)
	}

	return buf.String()
}

func sampleIssues(t *testing.T) (dir string, issues []rules.Issue) {
	t.Helper()

	dir = t.TempDir()
	path := filepath.Join(dir, "a.go")
	src := "package a\n\ts := \"ação\"; x := 42\nfunc f() {}\n"

	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	return dir, []rules.Issue{
		{ID: rules.RedundantImportAliasID, Path: path, Line: 1, Column: 1, Severity: rules.SeverityWarn, Flags: rules.IssueFixableFlag | rules.IssueFixedFlags},
		{ID: rules.ErrorNotWrappedID, Path: path, Line: 2, Column: 2, Severity: rules.SeverityError, Flags: rules.IssueFixableFlag},
		{ID: rules.NoMagicNumbersID, Path: path, Line: 2, Column: 24, Severity: rules.SeverityWarn, ArgStr1: "42"},
		{ID: rules.EmptyBlockID, Path: path, Line: 3, Column: 10, Severity: rules.SeverityInfo},
	}
}

func TestCount(t *testing.T) {
	t.Parallel()

	_, issues := sampleIssues(t)

	// The fixed warning and the info do not fail with fail-on warn; the error and warning do.
	want := counts{total: 4, errors: 1, warnings: 2, infos: 1, fixed: 1, fixables: 1, failing: 2}

	if got := count(issues, rules.FailOnWarn); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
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
		rep := &report{failOn: c.failOn, counts: count(c.issues, c.failOn)}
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

	dir, issues := sampleIssues(t)
	got := writeReport(t, dir, formatJSON, slices.Chunk(issues, 1))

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

	if err := json.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, got)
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

	got := writeReport(t, dir, formatJSON, slices.Chunk([]rules.Issue{{ID: rules.NoMagicNumbersID, Path: path, Line: 2, Column: 16}}, 1))

	if strings.Contains(got, `"source"`) {
		t.Fatalf("expected source to be omitted for a %d-byte line", 6000)
	}
}

func TestWriteSARIFDocument(t *testing.T) {
	t.Parallel()

	dir, issues := sampleIssues(t)
	got := writeReport(t, dir, formatSARIF, slices.Chunk(issues, 1))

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

	if err := json.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatalf("invalid SARIF JSON: %v\n%s", err, got)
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

	dir, issues := sampleIssues(t)
	concise := writeReport(t, dir, formatConcise, slices.Chunk(issues, 1))

	lines := strings.Split(strings.TrimSpace(concise), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 concise lines (fixed issue left out), got %q", concise)
	}

	if want := "a.go:2:2: error error-not-wrapped: "; !strings.HasPrefix(lines[0], want) || !strings.HasSuffix(lines[0], " [fixable]") {
		t.Fatalf("unexpected concise line: %q", lines[0])
	}

	gh := writeReport(t, dir, formatGitHub, slices.Chunk(issues, 1))

	first := strings.SplitN(gh, "\n", 2)[0]
	if !strings.HasPrefix(first, "::error file=a.go,line=2,col=2,title=serenity%3A error-not-wrapped::") {
		t.Fatalf("unexpected annotation: %q", first)
	}

	if !strings.Contains(gh, "::notice file=a.go,line=3") {
		t.Fatalf("expected info to become a notice: %q", gh)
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

	start := time.Now()
	got := writeReport(t, dir, formatPretty, slices.Chunk(issues, len(issues)))

	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("rendering 2000 issues on a 560 KB line took %v", elapsed)
	}

	block := strings.SplitN(got, issueSeparator, 3)[1]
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

// Every format writes the same bytes however the issues are split into chunks, with fixed
// issues, which some formats leave out, at the start.
func TestFormatsDoNotDependOnChunks(t *testing.T) {
	dir := t.TempDir()
	issues := make([]rules.Issue, 0, 9*600)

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
		want := writeReport(t, dir, format, slices.Chunk(issues, len(issues)))

		for _, size := range []int{1, 2, 1000} {
			if got := writeReport(t, dir, format, slices.Chunk(issues, size)); got != want {
				t.Fatalf("%v: chunks of %d issues give other bytes", format, size)
			}
		}

		if format == formatJSON || format == formatSARIF {
			var doc any
			if err := json.Unmarshal([]byte(want), &doc); err != nil {
				t.Fatalf("%v: %v", format, err)
			}
		}
	}
}

// TestJSONStringAtEveryOffset puts each kind of character at every place of the 8 bytes that
// are copied at once, with and without room left in the buffer.
func TestJSONStringAtEveryOffset(t *testing.T) {
	const plain = "abcdefghijklmnopqrst"

	for _, special := range []string{"", `"`, `\`, "\n", "\t", "\x00", "\x1f", "\x7f", "é", "界", "😀", "\u2028", "\xff", "\xe2\x80", `"\`} {
		for at := range len(plain) + 1 {
			for tail := range 10 {
				in := plain[:at] + special + plain[:tail]

				var want bytes.Buffer
				enc := json.NewEncoder(&want)
				enc.SetEscapeHTML(false)
				if err := enc.Encode(in); err != nil {
					t.Fatal(err)
				}

				for _, room := range []int{0, 1, 64} {
					var got, expected string
					out := appendJSONString(append(make([]byte, 0, 1+room), 'x'), in)
					if err := json.Unmarshal(out[1:], &got); err != nil {
						t.Fatalf("%q: %v in %s", in, err, out)
					}

					if err := json.Unmarshal(want.Bytes(), &expected); err != nil {
						t.Fatal(err)
					}

					if out[0] != 'x' || got != expected {
						t.Fatalf("%q became %q, want %q", in, got, expected)
					}
				}
			}
		}
	}
}
