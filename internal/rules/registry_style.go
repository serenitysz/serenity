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
}
