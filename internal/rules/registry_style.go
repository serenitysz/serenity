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
}
