package sample

func invalid(n int) int {
	n += 1 //serenity:ignore use-inc-dec // want `suppression has no reason; write one after a colon: "//serenity:ignore use-inc-dec: <reason>"`

	// want `suppression has no reason; write one after a colon: "//serenity:ignore use-inc-dec: <reason>"`
	n += 1 //serenity:ignore use-inc-dec:

	// A comment that covers nothing goes away, whatever its reason.
	n++ //serenity:ignore use-inc-dec // want `suppression for rule "use-inc-dec" does not match any issue`

	//serenity:ignore // want `suppression names no rule; write "//serenity:ignore <rule>: <reason>"`

	//serenity:ignore: a reason // want `suppression names no rule; write "//serenity:ignore <rule>: <reason>"`

	//serenity:ignore all: everything // want `"all" is not a rule; name the rules, or skip the file with files.exclude in the config`

	//serenity:ignore use-inc-decs: a typo // want `unknown rule "use-inc-decs"; did you mean "use-inc-dec"?`

	//serenity:ignore useContextFirst: in another style // want `unknown rule "useContextFirst"; did you mean "use-context-first"?`

	//serenity:ignore gosec: another linter // want `unknown rule "gosec"; the rules are in https://serenity-website-amber.vercel.app/docs/rules`

	//serenity:ignore parse-error: impossible // want `"parse-error" cannot be suppressed`

	//serenity:ignore-next-line use-inc-dec: not a form // want `"//serenity:ignore-next-line" is not a suppression; use "//serenity:ignore"`

	//serenity:ignore-begin use-inc-dec: not a form // want `"//serenity:ignore-begin" is not a suppression; use "//serenity:ignore"`

	//serenity:ignore_file use-inc-dec: not a form // want `"//serenity:ignore_file" is not a suppression; use "//serenity:ignore-file"`

	// @serenity-ignore-stop: not a form // want `"// @serenity-ignore-stop" is not a suppression; use "//serenity:ignore-start"`

	//serenity:disable use-inc-dec: not a form // want `"//serenity:disable" is not a suppression; use "//serenity:ignore"`

	// The rules that exist count, next to one that does not.
	n += 1 //serenity:ignore nope, use-inc-dec: reason // want `unknown rule "nope"; the rules are in https://serenity-website-amber.vercel.app/docs/rules`

	return n
}

//serenity:ignore-start: no rule // want `suppression names no rule; write "//serenity:ignore-start <rule>: <reason>"`

//serenity:ignore-end
