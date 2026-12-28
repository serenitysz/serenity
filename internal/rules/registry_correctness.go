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
}
