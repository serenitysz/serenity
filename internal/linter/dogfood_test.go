package linter

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/utils"
)

// Regression tests for false positives found by running Serenity on its own code.

func sliceCapacityRules() rules.LinterRulesGroup {
	return rules.LinterRulesGroup{BestPractices: &rules.BestPracticesRulesGroup{
		Use:              true,
		UseSliceCapacity: &rules.LinterBaseRule{Severity: "warn"},
	}}
}

func TestUseSliceCapacity_ReportsOnlySlicesGrownOncePerIteration(t *testing.T) {
	const src = `package sample

func Flagged(items []int, names map[string]int, text string, rest ...int) {
	a := make([]int, 0)
	for _, item := range items {
		a = append(a, item)
	}

	b := []string{}
	for name := range names {
		b = append(b, name)
	}

	var c []rune
	for _, r := range text {
		c = append(c, r)
	}

	d := make([]int, 0)
	for _, v := range rest {
		d = append(d, v)
	}
	_, _, _, _ = a, b, c, d
}

func NotFlagged(items []int, ch chan int, n int, seq func(func(int) bool)) {
	sized := make([]int, len(items)) // already has its length, and so its capacity
	_ = sized

	withCap := make([]int, 0, len(items))
	for _, item := range items {
		withCap = append(withCap, item)
	}

	fromChan := []int{}
	for v := range ch { // a channel has no length to give
		fromChan = append(fromChan, v)
	}

	fromInt := []int{}
	for i := range n { // len(n) would not compile
		fromInt = append(fromInt, i)
	}

	fromSeq := []int{}
	for v := range seq {
		fromSeq = append(fromSeq, v)
	}

	early := []int{}
	for _, item := range items {
		if item < 0 {
			break
		}
		early = append(early, item)
	}

	nested := []int{}
	for range items {
		for _, item := range items {
			nested = append(nested, item)
		}
	}

	usedBefore := []int{}
	usedBefore = append(usedBefore, 1)
	for _, item := range items {
		usedBefore = append(usedBefore, item)
	}

	filtered := []int{} // appends under a condition: the final length is unknown
	for _, item := range items {
		if item > 0 {
			filtered = append(filtered, item)
		}
	}

	shadowed := []int{}
	for _, item := range items {
		shadowed := []int{}
		shadowed = append(shadowed, item)
		_ = shadowed
	}
	_, _, _, _, _, _, _, _, _ = withCap, fromChan, fromInt, fromSeq, early, nested, usedBefore, filtered, shadowed
}
// A block that declares the parameter's name again ranges over something else: len of an
// int or a channel would not compile or would mean something else.
func ShadowedRange(items []int, ok bool) []int {
	if ok {
		items := 10
		out := []int{}
		for v := range items {
			out = append(out, v)
		}
		return out
	}
	return items
}
`

	run := lintFile(t, src, sliceCapacityRules(), Options{})

	var got []string
	for _, issue := range run.issues {
		got = append(got, rules.FormatMessage(issue))
	}

	want := []string{
		`provide slice capacity when initializing "a" in function "Flagged"`,
		`provide slice capacity when initializing "b" in function "Flagged"`,
		`provide slice capacity when initializing "c" in function "Flagged"`,
		`provide slice capacity when initializing "d" in function "Flagged"`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// make and []T{} are fixed safely; var x []T starts nil, so it needs --unsafe.
	safe := lintFile(t, src, sliceCapacityRules(), Options{Write: true}).src
	for _, line := range []string{
		"a := make([]int, 0, len(items))",
		"b := make([]string, 0, len(names))",
		"var c []rune",
		"d := make([]int, 0, len(rest))",
	} {
		if !strings.Contains(safe, line) {
			t.Fatalf("--write: missing %q in\n%s", line, safe)
		}
	}

	unsafe := lintFile(t, src, sliceCapacityRules(), Options{Write: true, Unsafe: true}).src
	if !strings.Contains(unsafe, "c := make([]rune, 0, len(text))") {
		t.Fatalf("--write --unsafe: var not preallocated in\n%s", unsafe)
	}
}

func TestAmbiguousReturn_ComparesWholeTypes(t *testing.T) {
	const src = `package sample

import "go/ast"

func Distinct() ([]*ast.File, []string, map[string]int, func() error) { return nil, nil, nil, nil }

func Slices() ([]string, []string) { return nil, nil }

func Maps() (map[string][]int, map[string][]int) { return nil, nil }

func Structs() (struct{ a int }, struct{ a int }) { return struct{ a int }{}, struct{ a int }{} }

func Errors() (error, error) { return nil, nil }
`

	group := rules.LinterRulesGroup{Correctness: &rules.CorrectnessRulesGroup{
		Use:              true,
		AmbiguousReturns: &rules.AmbiguousReturnsRule{Severity: "warn", MaxUnnamedSameType: utils.Ptr(1)},
	}}

	got := messages(lintFile(t, src, group, Options{}).issues, rules.AmbiguousReturnID)
	want := []string{
		`function "Slices" returns 2 unnamed values of type "[]string"; limit is 1`,
		`function "Maps" returns 2 unnamed values of type "map[string][]int"; limit is 1`,
	}

	if !slices.Equal(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestExportedIdentifiers_SkipsGoTestEntryPoints(t *testing.T) {
	const src = `package sample

import "testing"

func TestParse_EmptyInput(t *testing.T) {}
func BenchmarkParse_Large(b *testing.B) {}
func FuzzParse_Bytes(f *testing.F)     {}
func ExampleParse_second()             {}
func Example_suffix()                  {}
func Testable_Thing()                  {}
func Helper_Thing()                    {}
`

	dir := t.TempDir()
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	pattern := "^[A-Z][A-Za-z0-9]*$"
	cfg := &rules.LinterOptions{Linter: rules.LinterRules{Use: true, Issues: &rules.LinterIssuesOptions{},
		Rules: rules.LinterRulesGroup{Naming: &rules.NamingRulesGroup{
			Use:                 true,
			ExportedIdentifiers: &rules.AnyPatternBasedRule{Severity: "warn", Pattern: &pattern},
		}},
	}}

	for file, want := range map[string]string{
		// Testable_Thing is not a test: after Test comes a lowercase letter.
		"sample_test.go": "Testable_Thing Helper_Thing",
		// Outside a _test.go file, go test runs nothing, so every name is checked.
		"sample.go": "TestParse_EmptyInput BenchmarkParse_Large FuzzParse_Bytes ExampleParse_second " +
			"Example_suffix Testable_Thing Helper_Thing",
	} {
		path := filepath.Join(dir, file)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}

		issues, err := New(cfg, Options{}).ProcessPath(path)
		if err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, msg := range messages(issues, rules.ExportedIdentifiersID) {
			name := strings.TrimPrefix(msg, `exported function "`)
			got = append(got, name[:strings.IndexByte(name, '"')])
		}

		if strings.Join(got, " ") != want {
			t.Fatalf("%s: flagged %v, want %s", file, got, want)
		}
	}
}

func TestRuleExclude_SkipsMatchingFilesOnly(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	const src = "package sample\n\nfunc F() int { return 42 }\n"

	for _, name := range []string{"a.go", "a_test.go", "gen/b.go", "gen/deep/c.go", "other/gen/d.go"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for _, caching := range []bool{false, true} {
		cfg := magicNumbersConfig(caching)
		cfg.Root = root
		cfg.Linter.Rules.BestPractices.NoMagicNumbers.Exclude = &[]string{"*_test.go", "gen/**"}

		issues, err := New(cfg, Options{}).ProcessPath(root)
		if err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, issue := range issues {
			rel, _ := filepath.Rel(root, issue.Path)
			got = append(got, filepath.ToSlash(rel))
		}
		slices.Sort(got)

		// gen/** is anchored at the config directory, so other/gen stays checked.
		if strings.Join(got, " ") != "a.go other/gen/d.go" {
			t.Fatalf("caching=%v: flagged %v", caching, got)
		}
	}
}

func TestMatchExclude(t *testing.T) {
	for _, tc := range []struct {
		pattern, path string
		want          bool
	}{
		{"*_test.go", "a_test.go", true},
		{"*_test.go", "deep/dir/a_test.go", true},
		{"*_test.go", "a.go", false},
		{"gen/**", "gen/a.go", true},
		{"gen/**", "gen/x/y/a.go", true},
		{"gen/**", "other/gen/a.go", false},
		{"**/gen/*.go", "gen/a.go", true},
		{"**/gen/*.go", "x/gen/a.go", true},
		{"**/gen/*.go", "x/gen/y/a.go", false},
		{"internal/*/zz_*.go", "internal/rules/zz_gen.go", true},
		{"internal/*/zz_*.go", "internal/a/b/zz_gen.go", false},
		// As in .gitignore: a leading ./ or / anchors at the config folder, a pattern that
		// matches a directory covers everything below it, a trailing / matches only
		// directories, and a pattern without a slash matches a name at any depth.
		{"./gen/**", "gen/a.go", true},
		{"./gen/*.go", "gen/a.go", true},
		{"/main.go", "main.go", true},
		{"/main.go", "cmd/main.go", false},
		{"internal/gen", "internal/gen/a.go", true},
		{"internal/gen", "internal/gen/x/a.go", true},
		{"internal/gen", "internal/generated/a.go", false},
		{"internal/gen/", "internal/gen/a.go", true},
		{"gen/", "x/gen/a.go", true},
		{"gen/", "x/gen", false},
		{"mocks", "a/mocks/m.go", true},
		{"mocks", "a/mocksx/m.go", false},
	} {
		if got := rules.MatchExclude(tc.pattern, tc.path); got != tc.want {
			t.Errorf("MatchExclude(%q, %q) = %v, want %v", tc.pattern, tc.path, got, tc.want)
		}
	}

	if rules.ValidateExclude("gen/[a-") == nil {
		t.Error("a malformed pattern must be rejected")
	}

	for _, pattern := range []string{"../shared/**", "a/../b", "/", "./"} {
		if rules.ValidateExclude(pattern) == nil {
			t.Errorf("ValidateExclude(%q) accepted a pattern that can match nothing", pattern)
		}
	}
}

// Builds without version flags share one version string, so the index's build must change when
// the executable does, or an upgraded binary reuses results computed by its old rules.
func TestCacheKeyChangesWithTheExecutable(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "serenity")
	if err := os.WriteFile(exe, []byte("old build"), 0o755); err != nil {
		t.Fatal(err)
	}

	saved := executablePath
	executablePath = func() (string, error) { return exe, nil }
	t.Cleanup(func() { executablePath = saved })

	cfg := magicNumbersConfig(true)
	before := newCacheStore(cfg, false)

	if again := newCacheStore(cfg, false); again.build != before.build || again.path != before.path {
		t.Fatal("the key must be stable for the same executable")
	}

	if err := os.WriteFile(exe, []byte("new build!"), 0o755); err != nil {
		t.Fatal(err)
	}

	if newCacheStore(cfg, false).build == before.build {
		t.Fatal("a rebuilt executable must not reuse the old cache entries")
	}
}

// An exported package variable can be assigned by another package or set with -ldflags -X,
// neither of which the package shows, so it must not be offered as a constant.
func TestAlwaysPreferConst_SkipsExportedPackageVariables(t *testing.T) {
	const src = `package sample

var Version = "dev"

var region = "eu-west-1"

func Use() string { return Version + region }
`

	group := rules.LinterRulesGroup{BestPractices: &rules.BestPracticesRulesGroup{
		Use:               true,
		AlwaysPreferConst: &rules.LinterBaseRule{Severity: "warn"},
	}}

	got := messages(lintFile(t, src, group, Options{}).issues, rules.AlwaysPreferConstID)
	if strings.Join(got, "|") != `replace variable "region" with a constant` {
		t.Fatalf("got %q", got)
	}
}

// A cache entry cut short anywhere, or with a path reference past its inputs, must be
// rejected without a panic: the next run then lints the package again.
func TestCacheDecodingRejectsDamagedEntries(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")
	for _, name := range []string{path, filepath.Join(dir, "b.go")} {
		if err := os.WriteFile(name, []byte("package a\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	inputs, err := loadPackageInputs([]string{path})
	if err != nil {
		t.Fatal(err)
	}

	shared := &rules.Edit{Text: "import", Start: 9, End: 9}
	issues := []rules.Issue{
		{Path: path, Line: 300, Column: 2, ID: 3, ArgStr1: "x", ArgInt1: 1 << 20, EndColumn: 1 << 21},
		{Path: path, Line: 301, Column: 1, ID: 4, Flags: rules.IssueFixableFlag, Fix: &rules.Edit{Start: 1, End: 3, Next: shared}},
		{Path: path, Line: 302, Column: 1, ID: 4, Flags: rules.IssueUnsafeFixableFlag, Fix: &rules.Edit{Text: "y", End: 1, Next: shared}},
	}
	inputs[0].Suppressed = 3
	store := &cacheStore{enabled: true, mutating: true, path: filepath.Join(t.TempDir(), "index"), build: "build"}
	store.save("key", inputs, [][]rules.Issue{issues}, readOtherFiles([]string{path}))

	if err := store.close(); err != nil {
		t.Fatal(err)
	}

	load := func() ([]rules.Issue, bool) {
		store.open()
		probed := slices.Clone(inputs)
		probed[0].Issues, probed[0].Suppressed = 0, 0
		got, ok := store.load("key", probed, nil)

		return got, ok && suppressedIn(probed) == 3
	}

	got, ok := load()
	if !ok || !reflect.DeepEqual(got, issues) {
		t.Fatalf("round-tripped to %+v, %v, want %+v", got, ok, issues)
	}

	if got[1].Fix.Next != got[2].Fix.Next {
		t.Error("two fixes no longer share an edit")
	}

	// A run that does not write leaves the fixes out.
	store.mutating = false
	if got, ok = load(); !ok || len(got) != len(issues) || got[1].Fix != nil || !got[1].IsFixable() {
		t.Errorf("without fixes: got %+v, %v", got, ok)
	}

	store.mutating = true

	data, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatal(err)
	}

	for n := range len(data) {
		if err := os.WriteFile(store.path, data[:n], 0o644); err != nil {
			t.Fatal(err)
		}

		if _, ok := load(); ok {
			t.Fatalf("an index cut to %d of %d bytes was accepted", n, len(data))
		}
	}

	// Damage inside the file must not crash the run, whatever it decodes to.
	for i := range data {
		damaged := slices.Clone(data)
		damaged[i] ^= 0xff

		if err := os.WriteFile(store.path, damaged, 0o644); err != nil {
			t.Fatal(err)
		}

		load()
	}
}
