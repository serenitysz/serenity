package sample

func invalid(n int) int {
	n += 1 // @serenity-ignore prefer-inc-dec // want `suppression has no reason; write one after a colon: "@serenity-ignore prefer-inc-dec: <reason>"`

	// want `suppression has no reason; write one after a colon: "@serenity-ignore prefer-inc-dec: <reason>"`
	n += 1 // @serenity-ignore prefer-inc-dec:

	// A comment that covers nothing goes away, whatever its reason.
	n++ // @serenity-ignore prefer-inc-dec // want `suppression for rule "prefer-inc-dec" does not match any issue`

	// @serenity-ignore // want `suppression names no rule; write "@serenity-ignore <rule>: <reason>"`

	// @serenity-ignore: a reason // want `suppression names no rule; write "@serenity-ignore <rule>: <reason>"`

	// @serenity-ignore all: everything // want `"all" is not a rule; name the rules, or skip the file with go.exclude in the config`

	// @serenity-ignore prefer-inc-decs: a typo // want `unknown rule "prefer-inc-decs"; did you mean "prefer-inc-dec"?`

	// @serenity-ignore useContextInFirstParam: a config key // want `unknown rule "useContextInFirstParam"; did you mean "context-first-param"?`

	// @serenity-ignore gosec: another linter // want `unknown rule "gosec"; the rules are in https://serenity-website-amber.vercel.app/docs/rules`

	// @serenity-ignore parse-error: impossible // want `"parse-error" cannot be suppressed`

	// @serenity-ignore-next-line prefer-inc-dec: not a form // want `"@serenity-ignore-next-line" is not a suppression; use "@serenity-ignore"`

	// @serenity-ignore-begin prefer-inc-dec: not a form // want `"@serenity-ignore-begin" is not a suppression; use "@serenity-ignore"`

	// The rules that exist count, next to one that does not.
	n += 1 // @serenity-ignore nope, prefer-inc-dec: reason // want `unknown rule "nope"; the rules are in https://serenity-website-amber.vercel.app/docs/rules`

	return n
}

// @serenity-ignore-start: no rule // want `suppression names no rule; write "@serenity-ignore-start <rule>: <reason>"`

// @serenity-ignore-end
