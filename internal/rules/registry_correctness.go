package rules

var correctnessRules = []RuleMetadata{
	{
		ID:      NoEmptyBlocksID,
		Name:    "no-empty-blocks",
		Summary: "Remove empty blocks, or write what they were meant to do.",
		Message: "empty block[ in function %1]; remove it or add a clarifying comment",
		Preset:  Strict,
		Wrong: `
func load() {
	if err := read(); err != nil {
	}
}`,
		Right: `
func load() {
	if err := read(); err != nil {
		report(err)
	}
}`,
		Same: []string{"revive empty-block"},
	},
	{
		ID:       NoAmbiguousReturnsID,
		Name:     "no-ambiguous-returns",
		Summary:  "Name results that share a type, so that callers can tell them apart.",
		Message:  "function %1 returns %n unnamed values of type %2; limit is %m",
		Preset:   Strict,
		Defaults: RuleConfig{Max: new(uint16(1))},
		Settings: []Setting{{Key: "max", Summary: "The most results of one type that can go without names."}},
		Wrong: `
func bounds() (int, int)`,
		Right: `
func bounds() (low, high int)`,
		Same:    []string{"revive confusing-results"},
		Similar: []string{"gocritic unnamedResult"},
	},
	{
		ID:      NoBoolLiteralCompareID,
		Name:    "no-bool-literal-compare",
		Summary: "Drop comparisons with true and false.",
		Message: "simplify boolean literal expressions[ in function %1]",
		Preset:  Strict,
		Fixes:   IssueFixableFlag | IssueUnsafeFixableFlag,
		Unsafe:  "the operand may not be a plain bool",
		Wrong: `
func canStart(ready bool) bool {
	return ready == true
}`,
		Right: `
func canStart(ready bool) bool {
	return ready
}`,
		Same: []string{"revive bool-literal-in-expr", "staticcheck S1002"},
	},
	{
		ID:      NoBasicContextKeysID,
		Name:    "no-basic-context-keys",
		Summary: "Give context keys a type of their own, so that no other package can use the same one.",
		Message: "context key has type %a, which other packages can use too; declare a type for it",
		Preset:  Strict,
		Wrong: `
func withUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, "user", u)
}`,
		Right: `
type userKey struct{}

func withUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}`,
		Same: []string{"revive context-keys-type", "staticcheck SA1029"},
	},
	{
		ID:      NoUnreachableCodeID,
		Name:    "no-unreachable-code",
		Summary: "Remove code that never runs, such as what comes after a return.",
		Message: "this code never runs, because of the " +
			"{return|break|continue|goto|call of %a|call of %a|statement|statement} above it",
		Preset: Strict,
		Wrong: `
func load(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
		return nil
	}

	return data
}`,
		Right: `
func load(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}

	return data
}`,
		Same: []string{"revive unreachable-code", "govet unreachable"},
	},
	{
		ID:      NoExitAfterDeferID,
		Name:    "no-exit-after-defer",
		Summary: "Do not end the program in a function that has deferred something: it does not run.",
		Message: "%a ends the program, so what line %n defers does not run",
		Preset:  Strict,
		Wrong: `
func main() {
	f, err := os.Create("report.txt")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	if err := write(f); err != nil {
		log.Fatal(err)
	}
}`,
		Right: `
func main() {
	if err := report(); err != nil {
		log.Fatal(err)
	}
}

func report() error {
	f, err := os.Create("report.txt")
	if err != nil {
		return err
	}
	defer f.Close()

	return write(f)
}`,
		Same: []string{"revive defer", "gocritic exitAfterDefer"},
	},
	{
		ID:      NoIdenticalBranchesID,
		Name:    "no-identical-branches",
		Summary: "Do not write the same code in two branches of an if or a switch.",
		Message: "{both branches do the same, so the condition decides nothing|" +
			"this branch does the same as the one at line %m; join them}",
		Preset: Strict,
		Settings: []Setting{{
			Key: "allow", Values: `enum:"default"`, Example: `["default"]`,
			Summary: "With \"default\", the default of a switch can do the same as one of its cases.",
		}},
		Wrong: `
func price(member bool, amount int) int {
	if member {
		return amount * 9 / 10
	} else {
		return amount * 9 / 10
	}
}`,
		Right: `
func price(member bool, amount int) int {
	if member {
		return amount * 9 / 10
	}

	return amount
}`,
		Same: []string{
			"revive identical-branches", "revive identical-ifelseif-branches", "revive identical-switch-branches",
			"gocritic dupBranchBody",
		},
	},
	{
		ID:       NoIdenticalConditionsID,
		Name:     "no-identical-conditions",
		Summary:  "Do not ask the same twice in a chain of else if, or in a switch.",
		Message:  "line %n asks the same, so this is never true here",
		Preset:   Recommended,
		Defaults: RuleConfig{Severity: "error"},
		Wrong: `
func grade(score int) string {
	switch {
	case score > 90:
		return "A"
	case score > 90:
		return "B"
	}

	return "C"
}`,
		Right: `
func grade(score int) string {
	switch {
	case score > 90:
		return "A"
	case score > 80:
		return "B"
	}

	return "C"
}`,
		Same: []string{
			"revive identical-ifelseif-conditions", "revive identical-switch-conditions",
			"staticcheck SA4014", "gocritic dupCase",
		},
	},
	{
		ID:       NoIdenticalOperandsID,
		Name:     "no-identical-operands",
		Summary:  "Do not give an operator the same on both sides.",
		Message:  "%a has the same operand twice; one of them should be something else",
		Preset:   Recommended,
		Defaults: RuleConfig{Severity: "error"},
		Wrong: `
func isInside(x, y, size int) bool {
	return x < size && x < size
}`,
		Right: `
func isInside(x, y, size int) bool {
	return x < size && y < size
}`,
		Same:    []string{"revive constant-logical-expr", "staticcheck SA4000", "gocritic dupSubExpr"},
		Similar: []string{"govet bools"},
	},
	{
		ID:      NoInvalidDatesID,
		Name:    "no-invalid-dates",
		Summary: "Give time.Date numbers that a date can have: it makes another date of the others.",
		Message: "{there is no %a %b, so time.Date gives another date|" +
			"time.Date panics when the location is nil; use time.UTC or time.Local}",
		Preset: Strict,
		Wrong: `
var deadline = time.Date(2026, 11, 31, 0, 0, 0, 0, time.UTC)`,
		Right: `
var deadline = time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)`,
		Same: []string{"revive time-date"},
	},
	{
		ID:      NoInvalidStructTagsID,
		Name:    "no-invalid-struct-tags",
		Summary: "Write struct tags that the packages which read them understand: they ignore the others.",
		Message: "{the struct tag is malformed; write key:\"value\", with a space before the next key|" +
			"the tag has %a twice, and only the first one counts|" +
			"another field has the name %2 for %a too|" +
			"%a has no option %2|" +
			"before Go 1.24, %a has no option %2|" +
			"%a does not see %b, which is not exported|" +
			"with an option after it, - is the name of the field for %a; write only - to leave it out|" +
			"%2 is not a value of the type of the field}",
		Preset: Strict,
		Settings: []Setting{{
			Key: "allow", Example: `["db", "json:inline"]`,
			Summary: "The keys to leave alone, such as \"db\", and the options to accept, such as \"json:inline\".",
		}},
		Wrong: "\ntype User struct {\n" +
			"	Name  string `json:\"name\"`\n" +
			"	Email string `json:\"email,omitemtpy\"`\n" +
			"}",
		Right: "\ntype User struct {\n" +
			"	Name  string `json:\"name\"`\n" +
			"	Email string `json:\"email,omitempty\"`\n" +
			"}",
		Same: []string{"revive struct-tag", "govet structtag", "staticcheck SA5008"},
	},
	{
		ID:      NoRecoverOutsideDeferID,
		Name:    "no-recover-outside-defer",
		Summary: "Call recover in a function that is deferred: it does nothing anywhere else.",
		Message: "{recover runs too early here to stop a panic|nothing defers this function, so recover stops no panic|" +
			"nothing defers %a, so recover stops no panic}; defer a function that calls it",
		Preset:   Recommended,
		Defaults: RuleConfig{Severity: "error"},
		Wrong: `
func run(job func()) {
	defer recover()

	job()
}`,
		Right: `
func run(job func()) {
	defer func() {
		if cause := recover(); cause != nil {
			log.Println("job failed:", cause)
		}
	}()

	job()
}`,
		Same: []string{"revive defer"},
	},
	{
		ID:       NoReturnInDeferID,
		Name:     "no-return-in-defer",
		Summary:  "Do not return a value from a deferred function: nothing gets it.",
		Message:  "nothing gets what a deferred function returns; give it to a named result of the function around",
		Preset:   Recommended,
		Defaults: RuleConfig{Severity: "error"},
		Wrong: `
func save(f *os.File) error {
	defer func() error {
		return f.Close()
	}()

	return write(f)
}`,
		Right: `
func save(f *os.File) (err error) {
	defer func() {
		err = errors.Join(err, f.Close())
	}()

	return write(f)
}`,
		Same: []string{"revive defer"},
	},
	{
		ID:       NoUnconditionalRecursionID,
		Name:     "no-unconditional-recursion",
		Summary:  "Do not write a function that calls itself every time that it runs: it never ends.",
		Message:  "%a calls itself here every time that it runs, so it never ends",
		Preset:   Recommended,
		Defaults: RuleConfig{Severity: "error"},
		Wrong: `
type Celsius int

func (c Celsius) String() string {
	return c.String() + "°C"
}`,
		Right: `
type Celsius int

func (c Celsius) String() string {
	return strconv.Itoa(int(c)) + "°C"
}`,
		Same: []string{"revive unconditional-recursion", "staticcheck SA5007"},
	},
	{
		ID:       NoValueReceiverChangesID,
		Name:     "no-value-receiver-changes",
		Summary:  "Give a method that changes its receiver a pointer: any other receiver is a copy.",
		Message:  "the receiver is a copy, and nothing reads this change of %a; use a pointer receiver",
		Preset:   Recommended,
		Defaults: RuleConfig{Severity: "error"},
		Wrong: `
type Counter struct{ total int }

func (c Counter) Add(n int) {
	c.total += n
}`,
		Right: `
type Counter struct{ total int }

func (c *Counter) Add(n int) {
	c.total += n
}`,
		Same: []string{"revive modifies-value-receiver", "staticcheck SA4005"},
	},
	{
		ID:      NoWrongMarshalReceiverID,
		Name:    "no-wrong-marshal-receiver",
		Summary: "Give methods such as MarshalJSON a value receiver, and those such as UnmarshalJSON a pointer.",
		Message: "{%a is only for pointers, so a value can be written without it; use a value receiver|" +
			"%a reads into a copy; use a pointer receiver}",
		Preset: All,
		Wrong: `
type Level int

func (l *Level) MarshalText() ([]byte, error) {
	return []byte(names[*l]), nil
}`,
		Right: `
type Level int

func (l Level) MarshalText() ([]byte, error) {
	return []byte(names[l]), nil
}`,
		Same: []string{"revive marshal-receiver"},
	},
	{
		ID:      NoRedundantBoolIfID,
		Name:    "no-redundant-bool-if",
		Summary: "Use a condition as it is instead of an if that turns it into true or false.",
		Message: "{return the condition|return the opposite of the condition|" +
			"assign the condition|assign the opposite of the condition} " +
			"instead of choosing between true and false",
		Preset: Strict,
		Fixes:  IssueFixableFlag | IssueUnsafeFixableFlag,
		Unsafe: "a condition with a bool type of its own needs a conversion, both x < y and x >= y are false " +
			"with numbers that can be NaN, and a call in the condition may change the i of list[i]",
		Wrong: `
func isAdult(age int) bool {
	if age >= 18 {
		return true
	}

	return false
}`,
		Right: `
func isAdult(age int) bool {
	return age >= 18
}`,
		Same: []string{"revive unnecessary-if", "staticcheck S1008"},
	},
}
