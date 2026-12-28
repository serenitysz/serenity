package rules

var complexityRules = []RuleMetadata{
	{
		ID:       MaxFuncLinesID,
		Name:     "max-func-lines",
		Summary:  "Split long functions into steps with clear names.",
		Message:  "function[ %1] has %m lines; limit is %n",
		Preset:   All,
		Defaults: RuleConfig{Max: new(uint16(40))},
		Settings: []Setting{{Key: "max", Summary: "The most lines that a function can have."}},
		With:     `{ "max": 4 }`,
		Wrong: `
func greet(name string) {
	name = strings.TrimSpace(name)
	text := "hello " + name
	send(text)
	log(text)
}`,
		Right: `
func greet(name string) {
	text := greeting(name)
	deliver(text)
}

func greeting(name string) string {
	return "hello " + strings.TrimSpace(name)
}`,
		Same: []string{"revive function-length", "funlen"},
	},
	{
		ID:       MaxLineLengthID,
		Name:     "max-line-length",
		Summary:  "Wrap long lines, so that they fit in reviews and split panes.",
		Message:  "line has %m characters; limit is %n",
		Preset:   All,
		Defaults: RuleConfig{Max: new(uint16(80))},
		Settings: []Setting{{Key: "max", Summary: "The most characters that a line can have."}},
		With:     `{ "max": 40 }`,
		Wrong: `
func send(ctx context.Context, to, subject string) error`,
		Right: `
func send(
	ctx context.Context,
	to, subject string,
) error`,
		Same: []string{"revive line-length-limit", "lll"},
	},
}
