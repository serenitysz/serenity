package linter

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/utils"
)

func TestProcessPath_ContextAwareRules(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "sample.go")

	src := `package sample

func nested() (err error) {
	for i := 0; i < 1; i++ {
		func() {
			defer println(i)
		}()
	}

	return
}

func direct() {
	for i := 0; i < 1; i++ {
		defer println(i)
	}
}
`

	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{
			Use: true,
			Rules: rules.LinterRulesGroup{
				BestPractices: &rules.BestPracticesRulesGroup{
					Use: true,
					NoBareReturns: &rules.LinterBaseRule{
						Severity: "warn",
					},
					NoDeferInLoop: &rules.LinterBaseRule{
						Severity: "warn",
					},
				},
			},
			Issues: &rules.LinterIssuesOptions{},
		},
	}

	l := New(cfg, Options{})
	issues, err := l.ProcessPath(path)
	if err != nil {
		t.Fatalf("ProcessPath failed: %v", err)
	}

	counts := make(map[uint16]int, len(issues))

	for _, issue := range issues {
		counts[issue.ID]++
	}

	if got := counts[rules.NoBareReturnsID]; got != 1 {
		t.Fatalf("expected 1 no-bare-returns issue, got %d", got)
	}

	if got := counts[rules.NoDeferInLoopID]; got != 1 {
		t.Fatalf("expected 1 no-defer-in-loop issue, got %d", got)
	}
}

func TestProcessPath_ContextRichMessages(t *testing.T) {
	t.Parallel()

	// Widget does not match, so exported-identifiers reports it.
	exportedPattern := "^X"

	dir := t.TempDir()
	path := filepath.Join(dir, "sample.go")

	src := `package sample

import "context"

type Widget struct{}

func Handle(name string, ctx context.Context) {
	buf := make([]byte, 0)
	for i := range name {
		buf = append(buf, name[i])
	}

	count := 0
	count += 1
}
`

	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{
			Use: true,
			Rules: rules.LinterRulesGroup{
				BestPractices: &rules.BestPracticesRulesGroup{
					Use: true,
					UseContextInFirstParam: &rules.LinterBaseRule{
						Severity: "warn",
					},
					UseSliceCapacity: &rules.LinterBaseRule{
						Severity: "warn",
					},
				},
				Naming: &rules.NamingRulesGroup{
					Use: true,
					ExportedIdentifiers: &rules.AnyPatternBasedRule{
						Severity: "warn",
						Pattern:  &exportedPattern,
					},
				},
				Style: &rules.StyleRulesGroup{
					Use: true,
					PreferIncDec: &rules.LinterBaseRule{
						Severity: "warn",
					},
				},
			},
			Issues: &rules.LinterIssuesOptions{},
		},
	}

	l := New(cfg, Options{})
	issues, err := l.ProcessPath(path)
	if err != nil {
		t.Fatalf("ProcessPath failed: %v", err)
	}

	got := make(map[uint16]string, len(issues))
	for _, issue := range issues {
		if _, exists := got[issue.ID]; exists {
			continue
		}

		got[issue.ID] = rules.FormatMessage(issue)
	}

	if got[rules.UseContextInFirstParamID] != `parameter "ctx" in function "Handle" has type context.Context and must be the first parameter` {
		t.Fatalf("unexpected context-first-param message: %q", got[rules.UseContextInFirstParamID])
	}

	if got[rules.UseSliceCapacityID] != `provide slice capacity when initializing "buf" in function "Handle"` {
		t.Fatalf("unexpected use-slice-capacity message: %q", got[rules.UseSliceCapacityID])
	}

	if got[rules.PreferIncDecID] != `use ++ or -- instead of += 1 or -= 1 for "count" in function "Handle"` {
		t.Fatalf("unexpected prefer-inc-dec message: %q", got[rules.PreferIncDecID])
	}

	if got[rules.ExportedIdentifiersID] != `exported type "Widget" does not match the configured naming pattern` {
		t.Fatalf("unexpected exported-identifiers message: %q", got[rules.ExportedIdentifiersID])
	}
}

func TestProcessPath_AlwaysPreferConstAcrossFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	files := map[string]string{
		"a.go": `package sample

var keep = 7
var report = 9
`,
		"b.go": `package sample

func touch() {
	keep = 8
}
`,
	}

	for name, src := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{
			Use: true,
			Rules: rules.LinterRulesGroup{
				BestPractices: &rules.BestPracticesRulesGroup{
					Use: true,
					AlwaysPreferConst: &rules.LinterBaseRule{
						Severity: "warn",
					},
				},
			},
			Issues: &rules.LinterIssuesOptions{},
		},
	}

	l := New(cfg, Options{})
	issues, err := l.ProcessPath(dir)
	if err != nil {
		t.Fatalf("ProcessPath failed: %v", err)
	}

	var reported []string

	for _, issue := range issues {
		if issue.ID == rules.AlwaysPreferConstID {
			name, _ := rules.SplitContext2(issue.ArgStr1)
			reported = append(reported, name)
		}
	}

	if len(reported) != 1 || reported[0] != "report" {
		t.Fatalf("expected only report to be flagged, got %v", reported)
	}
}

func TestProcessPath_CacheInvalidatesOnContentChange(t *testing.T) {
	dir := t.TempDir()
	cacheDir := t.TempDir()
	path := filepath.Join(dir, "sample.go")

	t.Setenv("SERENITY_CACHE_DIR", cacheDir)

	src1 := `package sample

var report = 7

func keep() { _ = report }
`

	src2 := `package sample

var report = 7

func keep() { report++   }
`

	if len(src1) != len(src2) {
		t.Fatalf("fixture lengths must match: %d != %d", len(src1), len(src2))
	}

	if err := os.WriteFile(path, []byte(src1), 0o644); err != nil {
		t.Fatalf("write first fixture: %v", err)
	}

	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{
			Use: true,
			Rules: rules.LinterRulesGroup{
				BestPractices: &rules.BestPracticesRulesGroup{
					Use: true,
					AlwaysPreferConst: &rules.LinterBaseRule{
						Severity: "warn",
					},
				},
			},
			Issues: &rules.LinterIssuesOptions{},
		},
		Performance: &rules.PerformanceOptions{
			Use:     true,
			Caching: utils.Ptr(true),
		},
	}

	l := New(cfg, Options{})

	firstIssues, err := l.ProcessPath(path)
	if err != nil {
		t.Fatalf("first ProcessPath failed: %v", err)
	}

	if got := countIssuesByID(firstIssues, rules.AlwaysPreferConstID); got != 1 {
		t.Fatalf("expected 1 always-prefer-const issue before mutation, got %d", got)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat fixture: %v", err)
	}

	stamp := info.ModTime().Round(0)
	if err := os.WriteFile(path, []byte(src2), 0o644); err != nil {
		t.Fatalf("write second fixture: %v", err)
	}
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatalf("restore times: %v", err)
	}

	secondIssues, err := l.ProcessPath(path)
	if err != nil {
		t.Fatalf("second ProcessPath failed: %v", err)
	}

	if got := countIssuesByID(secondIssues, rules.AlwaysPreferConstID); got != 0 {
		t.Fatalf("expected cache invalidation after content change, got %d issues", got)
	}
}

func TestProcessPath_CachePreservesSyntheticIssuePath(t *testing.T) {
	dir := t.TempDir()
	cacheDir := t.TempDir()
	path := filepath.Join(dir, "sample.go")

	t.Setenv("SERENITY_CACHE_DIR", cacheDir)

	src := `// @serenity-ignore-all no-dot-imports: test
package sample

func keep() {}
`

	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{
			Use:    true,
			Rules:  rules.LinterRulesGroup{},
			Issues: &rules.LinterIssuesOptions{},
		},
		Performance: &rules.PerformanceOptions{
			Use:     true,
			Caching: utils.Ptr(true),
		},
	}

	l := New(cfg, Options{})

	if _, err := l.ProcessPath(path); err != nil {
		t.Fatalf("warm-up ProcessPath failed: %v", err)
	}

	issues, err := l.ProcessPath(path)
	if err != nil {
		t.Fatalf("cached ProcessPath failed: %v", err)
	}

	if len(issues) != 1 {
		t.Fatalf("expected 1 cached synthetic issue, got %d", len(issues))
	}

	if issues[0].ID != rules.UnusedSuppressionID {
		t.Fatalf("expected unused suppression warning, got issue id %d", issues[0].ID)
	}

	if issues[0].Filename() != path {
		t.Fatalf("expected cached issue path %q, got %q", path, issues[0].Filename())
	}
}

func TestProcessPath_CacheDoesNotRewriteOnMetadataOnlyChange(t *testing.T) {
	dir := t.TempDir()
	cacheDir := t.TempDir()
	path := filepath.Join(dir, "sample.go")

	t.Setenv("SERENITY_CACHE_DIR", cacheDir)

	src := `package sample

var report = 7
`

	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{
			Use: true,
			Rules: rules.LinterRulesGroup{
				BestPractices: &rules.BestPracticesRulesGroup{
					Use: true,
					AlwaysPreferConst: &rules.LinterBaseRule{
						Severity: "warn",
					},
				},
			},
			Issues: &rules.LinterIssuesOptions{},
		},
		Performance: &rules.PerformanceOptions{
			Use:     true,
			Caching: utils.Ptr(true),
		},
	}

	l := New(cfg, Options{})

	firstIssues, err := l.ProcessPath(path)
	if err != nil {
		t.Fatalf("first ProcessPath failed: %v", err)
	}

	if got := countIssuesByID(firstIssues, rules.AlwaysPreferConstID); got != 1 {
		t.Fatalf("expected 1 always-prefer-const issue, got %d", got)
	}

	probes, err := probePackageInputs([]string{path})
	if err != nil {
		t.Fatalf("probe cache path: %v", err)
	}

	entryPath, err := l.Cache.entryPath(probes)
	if err != nil {
		t.Fatalf("resolve cache entry path: %v", err)
	}

	before, err := os.Stat(entryPath)
	if err != nil {
		t.Fatalf("stat cache entry: %v", err)
	}

	time.Sleep(10 * time.Millisecond)

	nextTime := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, nextTime, nextTime); err != nil {
		t.Fatalf("touch source file: %v", err)
	}

	secondIssues, err := l.ProcessPath(path)
	if err != nil {
		t.Fatalf("second ProcessPath failed: %v", err)
	}

	if got := countIssuesByID(secondIssues, rules.AlwaysPreferConstID); got != 1 {
		t.Fatalf("expected cache hit after metadata-only change, got %d issues", got)
	}

	after, err := os.Stat(entryPath)
	if err != nil {
		t.Fatalf("stat cache entry after touch: %v", err)
	}

	if !before.ModTime().Equal(after.ModTime()) {
		t.Fatalf("expected cache entry to be reused without rewrite, before=%v after=%v", before.ModTime(), after.ModTime())
	}
}

func TestProcessPath_WriteIgnoresMaxIssuesAndFixesAllFiles(t *testing.T) {
	dir := t.TempDir()
	cacheDir := t.TempDir()

	t.Setenv("SERENITY_CACHE_DIR", cacheDir)

	const packageCount = 16

	for i := 1; i <= packageCount; i++ {
		pkgDir := filepath.Join(dir, fmt.Sprintf("pkg%02d", i))
		path := filepath.Join(pkgDir, "sample.go")

		if err := os.MkdirAll(pkgDir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", pkgDir, err)
		}

		src := "package pkg\n\nimport fmt \"fmt\"\n\nfunc handle() { _ = fmt.Sprintf(\"x\") }\n"
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	threads := 4
	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{
			Use: true,
			Rules: rules.LinterRulesGroup{
				Imports: &rules.ImportRulesGroup{
					Use: true,
					RedundantImportAlias: &rules.LinterBaseRule{
						Severity: "error",
					},
				},
			},
			Issues: &rules.LinterIssuesOptions{},
		},
		Performance: &rules.PerformanceOptions{
			Use:     true,
			Caching: utils.Ptr(true),
			Threads: &threads,
		},
	}

	writeRun := New(cfg, Options{Write: true, MaxIssues: 1})
	issues, err := writeRun.ProcessPath(dir)
	if err != nil {
		t.Fatalf("write ProcessPath failed: %v", err)
	}

	if len(issues) != packageCount {
		t.Fatalf("expected write run to report %d issues before applying fixes, got %d", packageCount, len(issues))
	}

	readRun := New(cfg, Options{MaxIssues: 1})
	followUp, err := readRun.ProcessPath(dir)
	if err != nil {
		t.Fatalf("follow-up ProcessPath failed: %v", err)
	}

	if len(followUp) != 0 {
		t.Fatalf("expected all files to be fixed during write run, got %d remaining issues", len(followUp))
	}
}

func TestProcessPath_MaxIssuesUsesStableTraversalOrder(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	const packageCount = 64

	for i := 1; i <= packageCount; i++ {
		pkgDir := filepath.Join(dir, fmt.Sprintf("pkg%03d", i))
		path := filepath.Join(pkgDir, "sample.go")

		if err := os.MkdirAll(pkgDir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", pkgDir, err)
		}

		src := fmt.Sprintf("package pkg%03d\n\nvar report = 7\n", i)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	threads := 8
	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{
			Use: true,
			Rules: rules.LinterRulesGroup{
				BestPractices: &rules.BestPracticesRulesGroup{
					Use: true,
					AlwaysPreferConst: &rules.LinterBaseRule{
						Severity: "warn",
					},
				},
			},
			Issues: &rules.LinterIssuesOptions{},
		},
		Performance: &rules.PerformanceOptions{
			Use:     true,
			Caching: utils.Ptr(false),
			Threads: &threads,
		},
	}

	expectedPath := filepath.Join(dir, "pkg001", "sample.go")

	for i := 0; i < 12; i++ {
		l := New(cfg, Options{MaxIssues: 1})
		issues, err := l.ProcessPath(dir)
		if err != nil {
			t.Fatalf("ProcessPath failed on iteration %d: %v", i, err)
		}

		if len(issues) != 1 {
			t.Fatalf("expected 1 issue on iteration %d, got %d", i, len(issues))
		}

		if issues[0].Filename() != expectedPath {
			t.Fatalf("expected stable first issue %q on iteration %d, got %q", expectedPath, i, issues[0].Filename())
		}
	}
}

func TestProcessPath_WriteAppliesSafeAutofixes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "sample.go")

	src := `package sample

func Handle(flag bool, items []int) bool {
	buf := []int{}
	for _, item := range items {
		buf = append(buf, item)
	}
	_ = buf

	count := 0
	count += 1

	if flag == true {
		return count > 0
	}

	return flag != false
}
`

	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{
			Use: true,
			Rules: rules.LinterRulesGroup{
				BestPractices: &rules.BestPracticesRulesGroup{
					Use:              true,
					UseSliceCapacity: &rules.LinterBaseRule{Severity: "warn"},
				},
				Correctness: &rules.CorrectnessRulesGroup{
					Use:                    true,
					BoolLiteralExpressions: &rules.LinterBaseRule{Severity: "warn"},
				},
				Style: &rules.StyleRulesGroup{
					Use:          true,
					PreferIncDec: &rules.LinterBaseRule{Severity: "warn"},
				},
			},
			Issues: &rules.LinterIssuesOptions{},
		},
	}

	l := New(cfg, Options{Write: true})
	issues, err := l.ProcessPath(path)
	if err != nil {
		t.Fatalf("ProcessPath failed: %v", err)
	}

	if len(issues) != 4 {
		t.Fatalf("expected 4 autofixed issues, got %d", len(issues))
	}

	for _, issue := range issues {
		if !issue.WasFixed() {
			t.Fatalf("expected issue %d to be marked as fixed", issue.ID)
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read rewritten file: %v", err)
	}

	got := string(data)
	if !strings.Contains(got, "buf := make([]int, 0, len(items))") {
		t.Fatalf("expected slice capacity autofix, got:\n%s", got)
	}
	if !strings.Contains(got, "count++") {
		t.Fatalf("expected prefer-inc-dec autofix, got:\n%s", got)
	}
	if !strings.Contains(got, "if flag {") {
		t.Fatalf("expected bool literal simplification in if, got:\n%s", got)
	}
	if !strings.Contains(got, "return flag") {
		t.Fatalf("expected bool literal simplification in return, got:\n%s", got)
	}
}

func TestProcessPath_UnsafeWriteReordersContextParam(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "sample.go")

	src := `package sample

import "context"

func Handle(name string, ctx context.Context, count int) {
	_, _, _ = name, ctx, count
}
`

	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{
			Use: true,
			Rules: rules.LinterRulesGroup{
				BestPractices: &rules.BestPracticesRulesGroup{
					Use:                    true,
					UseContextInFirstParam: &rules.LinterBaseRule{Severity: "warn"},
				},
			},
			Issues: &rules.LinterIssuesOptions{},
		},
	}

	safeRun := New(cfg, Options{Write: true})
	safeIssues, err := safeRun.ProcessPath(path)
	if err != nil {
		t.Fatalf("safe ProcessPath failed: %v", err)
	}

	if len(safeIssues) != 1 {
		t.Fatalf("expected 1 issue without unsafe autofix, got %d", len(safeIssues))
	}
	if safeIssues[0].WasFixed() {
		t.Fatalf("did not expect context issue to be fixed without --unsafe")
	}
	if !safeIssues[0].RequiresUnsafeFix() {
		t.Fatalf("expected context issue to require unsafe fix")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read original file: %v", err)
	}
	if !strings.Contains(string(data), "func Handle(name string, ctx context.Context, count int)") {
		t.Fatalf("expected signature to remain unchanged without --unsafe, got:\n%s", string(data))
	}

	unsafeRun := New(cfg, Options{Write: true, Unsafe: true})
	unsafeIssues, err := unsafeRun.ProcessPath(path)
	if err != nil {
		t.Fatalf("unsafe ProcessPath failed: %v", err)
	}

	if len(unsafeIssues) != 1 {
		t.Fatalf("expected 1 issue with unsafe autofix, got %d", len(unsafeIssues))
	}
	if !unsafeIssues[0].WasFixed() {
		t.Fatalf("expected unsafe context issue to be marked as fixed")
	}

	updated, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read rewritten file: %v", err)
	}

	if !strings.Contains(string(updated), "func Handle(ctx context.Context, name string, count int)") {
		t.Fatalf("expected context parameter to move first, got:\n%s", string(updated))
	}
}

func countIssuesByID(issues []rules.Issue, id uint16) int {
	count := 0

	for _, issue := range issues {
		if issue.ID == id {
			count++
		}
	}

	return count
}
