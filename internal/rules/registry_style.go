package rules

var styleRules = []RuleMetadata{
	{
		ID:      UseIncDecID,
		Name:    "use-inc-dec",
		Summary: "Use ++ and -- to change a value by one.",
		Message: "use ++ or -- instead of += 1 or -= 1[ for %1 in function %2]",
		Preset:  Strict,
		Fixes:   IssueFixableFlag,
		Wrong: `
func count(words []string) (n int) {
	for range words {
		n += 1
	}

	return n
}`,
		Right: `
func count(words []string) (n int) {
	for range words {
		n++
	}

	return n
}`,
		Same: []string{"revive increment-decrement"},
	},
	{
		ID:      NoBlankRangeValueID,
		Name:    "no-blank-range-value",
		Summary: "Leave _ out of a range that does not use the value.",
		Message: "leave _ out of the range; the loop does the same without it",
		Preset:  Strict,
		Fixes:   IssueFixableFlag,
		Wrong: `
func show(names []string) {
	for i, _ := range names {
		fmt.Println(i)
	}
}`,
		Right: `
func show(names []string) {
	for i := range names {
		fmt.Println(i)
	}
}`,
		Same: []string{"revive range", "staticcheck S1005"},
	},
	{
		ID:      NoRedundantVarDeclarationsID,
		Name:    "no-redundant-var-declarations",
		Summary: "Leave out the zero value of a variable, and a type that its value has already.",
		Message: "declaration of %1 {sets the zero value|repeats the type of the value}[; drop %2]",
		Preset:  Strict,
		Fixes:   IssueFixableFlag,
		Wrong: `
var retries int = 0`,
		Right: `
var retries int`,
		Same: []string{"revive var-declaration", "staticcheck ST1023", "staticcheck QF1011"},
	},
	{
		ID:      NoSuperfluousElseID,
		Name:    "no-superfluous-else",
		Summary: "Drop an else after a block that always leaves, to keep the usual path at the left.",
		Message: "the if block ends with {a return|a break|a continue|a goto|a call of %a|a call of %a}, " +
			"so drop this else and outdent its code",
		Preset: Strict,
		Fixes:  IssueFixableFlag,
		Settings: []Setting{{
			Key: "keepScope", Example: "true",
			Summary: "Allow an else when the code after it would see the variables that it, or its if, declares.",
		}},
		Wrong: `
func sign(n int) int {
	if n < 0 {
		return -1
	} else {
		return 1
	}
}`,
		Right: `
func sign(n int) int {
	if n < 0 {
		return -1
	}

	return 1
}`,
		Same: []string{"revive superfluous-else", "revive indent-error-flow"},
	},
	{
		ID:      NoSingleCaseSwitchID,
		Name:    "no-single-case-switch",
		Summary: "Use an if instead of a switch with one case.",
		Message: "this switch has only one case, so use an if instead",
		Preset:  Strict,
		Fixes:   IssueFixableFlag,
		Wrong: `
func skip(t *testing.T) {
	switch runtime.GOOS {
	case "windows":
		t.Skip("needs a terminal")
	}
}`,
		Right: `
func skip(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a terminal")
	}
}`,
		Same: []string{"revive unnecessary-stmt", "gocritic singleCaseSwitch"},
	},
	{
		ID:      NoUselessBreakID,
		Name:    "no-useless-break",
		Summary: "Leave out a break at the end of a case: a case ends there anyway.",
		Message: "{the case ends here anyway, so drop this break|" +
			"this break ends the %a, not the loop, and the case ends here anyway; " +
			"drop it, or leave the loop with a label or a return}",
		Preset: Strict,
		Fixes:  IssueFixableFlag | IssueUnsafeFixableFlag,
		Unsafe: "a break in a switch in a loop may have been meant for the loop, which it does not end",
		Wrong: `
func unit(size int) string {
	name := "B"

	switch {
	case size >= 1<<20:
		name = "MB"
		break
	case size >= 1<<10:
		name = "KB"
	}

	return name
}`,
		Right: `
func unit(size int) string {
	name := "B"

	switch {
	case size >= 1<<20:
		name = "MB"
	case size >= 1<<10:
		name = "KB"
	}

	return name
}`,
		Same: []string{"revive useless-break", "revive unnecessary-stmt", "staticcheck S1023", "staticcheck SA4011"},
	},
	{
		ID:      NoUselessFallthroughID,
		Name:    "no-useless-fallthrough",
		Summary: "List the values of a case that only falls through in the next one.",
		Message: "this case only falls through, so list its values in the next one instead",
		Preset:  Strict,
		Fixes:   IssueFixableFlag,
		Wrong: `
func isWeekend(day time.Weekday) bool {
	switch day {
	case time.Saturday:
		fallthrough
	case time.Sunday:
		return true
	}

	return false
}`,
		Right: `
func isWeekend(day time.Weekday) bool {
	switch day {
	case time.Saturday, time.Sunday:
		return true
	}

	return false
}`,
		Same: []string{"revive useless-fallthrough"},
	},
	{
		ID:      NoUselessReturnID,
		Name:    "no-useless-return",
		Summary: "Leave out a return at the end of a function without results: it ends there anyway.",
		Message: "the function ends here anyway, so drop this return",
		Preset:  Strict,
		Fixes:   IssueFixableFlag,
		Wrong: `
func greet(name string) {
	fmt.Println("Hello,", name)
	return
}`,
		Right: `
func greet(name string) {
	fmt.Println("Hello,", name)
}`,
		Same: []string{"revive unnecessary-stmt", "staticcheck S1023"},
	},
	{
		ID:      UseDefaultLastID,
		Name:    "use-default-last",
		Summary: "Put the default of a switch after its cases, where readers look for it.",
		Message: "move this default after the last case: it runs when no case matches, wherever it stands",
		Preset:  All,
		Fixes:   IssueFixableFlag,
		Wrong: `
func plural(n int) string {
	switch n {
	default:
		return "files"
	case 1:
		return "file"
	}
}`,
		Right: `
func plural(n int) string {
	switch n {
	case 1:
		return "file"
	default:
		return "files"
	}
}`,
		Same:    []string{"revive enforce-switch-style"},
		Similar: []string{"gocritic defaultCaseOrder"},
	},
	{
		ID:      UseEarlyReturnID,
		Name:    "use-early-return",
		Summary: "Leave early when a condition does not hold, to keep the usual path at the left.",
		Message: "{the else ends with a return|the else ends with a break|the else ends with a continue|" +
			"the else ends with a goto|the else ends with a call of %a|the else ends with a call of %a|" +
			"nothing comes after these %m lines}, " +
			"so turn the condition around to leave early, and outdent this block",
		Preset: Strict,
		Fixes:  IssueFixableFlag | IssueUnsafeFixableFlag,
		Unsafe: "with numbers that can be NaN, both x < y and x >= y are false",
		Settings: []Setting{
			{
				Key: "keepScope", Example: "true",
				Summary: "Allow an else when the code after it would see the variables that the if declares.",
			},
			{
				Key: "max", Example: "5",
				Summary: "The most lines of an if without an else that ends a function or a loop. Without it, any number.",
			},
		},
		Wrong: `
func remove(files map[string]int, name string) error {
	if files[name] > 0 {
		files[name]--
	} else {
		return fmt.Errorf("no file %s", name)
	}

	return nil
}`,
		Right: `
func remove(files map[string]int, name string) error {
	if files[name] <= 0 {
		return fmt.Errorf("no file %s", name)
	}

	files[name]--

	return nil
}`,
		Same:    []string{"revive early-return"},
		Similar: []string{"gocritic nestingReduce"},
	},
	{
		ID:      UseSwitchDefaultID,
		Name:    "use-switch-default",
		Summary: "Say with a default what a switch does when no case matches.",
		Message: "this switch does not say what happens when no case matches; add a default",
		Preset:  All,
		Wrong: `
func apply(mode string, c *Config) {
	switch mode {
	case "fast":
		c.Workers = 16
	case "slow":
		c.Workers = 1
	}
}`,
		Right: `
func apply(mode string, c *Config) error {
	switch mode {
	case "fast":
		c.Workers = 16
	case "slow":
		c.Workers = 1
	default:
		return fmt.Errorf("unknown mode %q", mode)
	}

	return nil
}`,
		Same: []string{"revive enforce-switch-style"},
	},
	{
		ID:      UseAnyID,
		Name:    "use-any",
		Summary: "Write any, the short name of interface{}.",
		Message: "use any instead of %a",
		Preset:  Strict,
		Fixes:   IssueFixableFlag,
		Wrong: `
type Event struct {
	Name string
	Data map[string]interface{}
}`,
		Right: `
type Event struct {
	Name string
	Data map[string]any
}`,
		Same: []string{"revive use-any", "modernize any"},
	},
	{
		ID:      UseNewID,
		Name:    "use-new",
		Summary: "Use new to get the address of a value, not a variable or a function that is only there for that.",
		Message: "use new(%a) instead of %b, which {is only there for its address|only returns the address of its parameter}",
		Preset:  Strict,
		Fixes:   IssueFixableFlag | IssueUnsafeFixableFlag,
		Unsafe:  "the value moves to the next statement, where other calls may run before it",
		Wrong: `
func defaults() Options {
	timeout := 30 * time.Second
	return Options{Timeout: &timeout}
}`,
		Right: `
func defaults() Options {
	return Options{Timeout: new(30 * time.Second)}
}`,
		Same: []string{"revive use-new", "modernize newexpr"},
	},
	{
		ID:       NoRedundantBuildTagsID,
		Name:     "no-redundant-build-tags",
		Summary:  "Do not say when to build a file when go knows it from another line, the file name or go.mod.",
		Message:  "{remove this line|write %1}: %b {it|the rest} already",
		Unsafe:   "a line with go1.21 or older also keeps the loops of that version, where the iterations share a variable",
		Preset:   Strict,
		Fixes:    IssueFixableFlag | IssueUnsafeFixableFlag,
		Comments: true,
		Wrong: `
//go:build linux
// +build linux

package disk`,
		Right: `
//go:build linux

package disk`,
		Same: []string{"revive redundant-build-tag", "modernize plusbuild"},
	},
	{
		ID:      NoRedundantTestMainExitID,
		Name:    "no-redundant-test-main-exit",
		Summary: "Do not call os.Exit with the result of m.Run: the test program does it, and after the deferred functions.",
		Message: "remove %a: the test program exits with the result of m.Run by itself",
		Unsafe:  "the deferred functions of TestMain run then, which os.Exit skips",
		Preset:  Strict,
		Fixes:   IssueFixableFlag | IssueUnsafeFixableFlag,
		Wrong: `
func TestMain(m *testing.M) {
	startDatabase()
	code := m.Run()
	stopDatabase()
	os.Exit(code)
}`,
		Right: `
func TestMain(m *testing.M) {
	startDatabase()
	defer stopDatabase()

	m.Run()
}`,
		Same: []string{"revive redundant-test-main-exit"},
	},
	{
		ID:      UseSlicesConcatID,
		Name:    "use-slices-concat",
		Summary: "Join slices with slices.Concat instead of an append for each: it is easier to read, and allocates once.",
		Message: "use slices.Concat instead of %n appends",
		Unsafe:  "slices.Concat gives nil instead of an empty slice when all the slices are empty",
		Preset:  Strict,
		Fixes:   IssueFixableFlag | IssueUnsafeFixableFlag,
		Wrong: `
func files(pkg Package) []string {
	names := append([]string{}, pkg.Files...)
	names = append(names, pkg.TestFiles...)

	return names
}`,
		Right: `
func files(pkg Package) []string {
	return slices.Concat(pkg.Files, pkg.TestFiles)
}`,
		Same:    []string{"revive use-slices-concat"},
		Similar: []string{"modernize appendclipped"},
	},
	{
		ID:      UseSlicesSortID,
		Name:    "use-slices-sort",
		Summary: "Sort with the package slices: it is faster than sort, and the compiler checks what it compares.",
		Message: "use %b instead of %a",
		Preset:  Strict,
		Fixes:   IssueFixableFlag,
		Wrong: `
func order(names []string, users []User) {
	sort.Strings(names)
	sort.Slice(users, func(i, j int) bool {
		return users[i].ID < users[j].ID
	})
}`,
		Right: `
func order(names []string, users []User) {
	slices.Sort(names)
	slices.SortFunc(users, func(a, b User) int {
		return cmp.Compare(a.ID, b.ID)
	})
}`,
		Same:    []string{"revive use-slices-sort", "modernize slicessort"},
		Similar: []string{"staticcheck S1032"},
	},
	{
		ID:      NoRedundantFormatID,
		Name:    "no-redundant-format",
		Summary: "Do not call a function that formats, such as fmt.Printf, for a text that has nothing to format.",
		Message: "%a has nothing to format here; use {%b|the text itself}",
		Preset:  Strict,
		Fixes:   IssueFixableFlag,
		Wrong: `
func usage(w io.Writer) {
	fmt.Fprintf(w, "usage: copy [flags] from to\n")
}`,
		Right: `
func usage(w io.Writer) {
	fmt.Fprint(w, "usage: copy [flags] from to\n")
}`,
		Same:    []string{"revive unnecessary-format"},
		Similar: []string{"staticcheck S1039", "perfsprint"},
	},
	{
		ID:      NoPaddedBlocksID,
		Name:    "no-padded-blocks",
		Summary: "Start and end a block with code, and not with an empty line.",
		Message: "drop the empty line at the {start|end} of this block",
		Preset:  All,
		Fixes:   IssueFixableFlag,
		Wrong: `
func area(width, height int) int {

	return width * height

}`,
		Right: `
func area(width, height int) int {
	return width * height
}`,
		Same: []string{"revive empty-lines", "whitespace"},
	},
	{
		ID:      NoMultilineIfInitID,
		Name:    "no-multiline-if-init",
		Summary: "Write a statement of several lines above an if, and not before its condition.",
		Message: "the statement before the condition takes %n lines; write it above the if",
		Preset:  All,
		Wrong: `
func open(name string) error {
	if err := connect(Options{
		Name:  name,
		Retry: true,
	}); err != nil {
		return fmt.Errorf("open %s: %w", name, err)
	}

	return nil
}`,
		Right: `
func open(name string) error {
	err := connect(Options{
		Name:  name,
		Retry: true,
	})
	if err != nil {
		return fmt.Errorf("open %s: %w", name, err)
	}

	return nil
}`,
		Same: []string{"revive multiline-if-init"},
	},
	{
		ID:      NoNestedStructsID,
		Name:    "no-nested-structs",
		Summary: "Give the struct in a field a name, so that other code can use its type.",
		Message: "the struct in field %1 has no name; declare a type for it",
		Preset:  All,
		Wrong: `
type Config struct {
	Server struct {
		Host string
		Port int
	}
}`,
		Right: `
type Config struct {
	Server Server
}

type Server struct {
	Host string
	Port int
}`,
		Same: []string{"revive nested-structs"},
	},
	{
		ID:      UseMapStyleID,
		Name:    "use-map-style",
		Summary: "Write all empty maps the same: with make, or as a literal.",
		Message: "{use make for an empty map, not a literal|use a literal for an empty map, not make}",
		Fixes:   IssueFixableFlag,
		Settings: []Setting{{
			Key: "style", Values: `enum:"make,literal"`, Example: `"make"`,
			Summary: "How to write an empty map: \"make\" for make(map[K]V), or \"literal\" for map[K]V{}.",
		}},
		With: `{ "style": "make" }`,
		Wrong: `
func count(words []string) map[string]int {
	counts := map[string]int{}
	for _, word := range words {
		counts[word]++
	}

	return counts
}`,
		Right: `
func count(words []string) map[string]int {
	counts := make(map[string]int)
	for _, word := range words {
		counts[word]++
	}

	return counts
}`,
		Same: []string{"revive enforce-map-style"},
	},
	{
		ID:      UseSliceStyleID,
		Name:    "use-slice-style",
		Summary: "Write all empty slices the same: with make, as a literal, or as nil.",
		Message: "{use make for an empty slice, not a literal|use a literal for an empty slice, not make|" +
			"use nil for an empty slice: declare it without a value, or write nil}",
		Fixes: IssueFixableFlag,
		Settings: []Setting{{
			Key: "style", Values: `enum:"make,literal,nil"`, Example: `"literal"`,
			Summary: "How to write an empty slice: \"make\" for make([]T, 0), \"literal\" for []T{}, or \"nil\" for " +
				"var list []T. The last one has no fix: a nil slice is null in JSON.",
		}},
		With: `{ "style": "literal" }`,
		Wrong: `
func tags() []string {
	return make([]string, 0)
}`,
		Right: `
func tags() []string {
	return []string{}
}`,
		Same: []string{"revive enforce-slice-style"},
	},
	{
		ID:      UseParamTypeStyleID,
		Name:    "use-param-type-style",
		Summary: "Write the type of parameters that share it the same everywhere: once, or after each name.",
		Message: "parameters %1 and %2 {have the same type; write it once, after the last name|" +
			"share a type; write it after each name}",
		Fixes: IssueFixableFlag,
		Settings: []Setting{{
			Key: "style", Values: `enum:"short,full"`, Example: `"short"`,
			Summary: "How to write the types: \"short\" for a, b int, or \"full\" for a int, b int.",
		}},
		With: `{ "style": "short" }`,
		Wrong: `
func resize(width int, height int) error`,
		Right: `
func resize(width, height int) error`,
		Same: []string{"revive enforce-repeated-arg-type-style", "gocritic paramTypeCombine"},
	},
	{
		ID:      UseResultTypeStyleID,
		Name:    "use-result-type-style",
		Summary: "Write the type of results that share it the same everywhere: once, or after each name.",
		Message: "results %1 and %2 {have the same type; write it once, after the last name|" +
			"share a type; write it after each name}",
		Fixes: IssueFixableFlag,
		Settings: []Setting{{
			Key: "style", Values: `enum:"short,full"`, Example: `"short"`,
			Summary: "How to write the types: \"short\" for a, b int, or \"full\" for a int, b int.",
		}},
		With: `{ "style": "short" }`,
		Wrong: `
func bounds() (low int, high int)`,
		Right: `
func bounds() (low, high int)`,
		Same: []string{"revive enforce-repeated-arg-type-style", "gocritic paramTypeCombine"},
	},
}
