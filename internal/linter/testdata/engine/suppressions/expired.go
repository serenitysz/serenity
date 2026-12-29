package sample

func expired(n int) int {
	n += 1 // @serenity-ignore use-inc-dec until 2020-02-29: a leap day // want `suppression was only until 2020-02-29; fix what it hides, or write a later date`

	n += 1 // @serenity-ignore use-inc-dec until 9999-12-31: it still counts

	// One that covers nothing goes away, whatever its date.
	n++ // @serenity-ignore use-inc-dec until 2020-02-29: nothing // want `suppression for rule "use-inc-dec" does not match any issue`

	// @serenity-ignore-start use-inc-dec until 2020-01-01: two of them // want `suppression was only until 2020-01-01; fix what it hides, or write a later date`
	n += 1
	n += 1
	// @serenity-ignore-end

	// want `suppression has no reason; write one after a colon: "@serenity-ignore use-inc-dec until 9999-12-31: <reason>"`
	n += 1 // @serenity-ignore use-inc-dec until 9999-12-31

	// want `suppression was only until 2020-01-01; fix what it hides, or write a later date` `suppression has no reason; write one after a colon: "@serenity-ignore use-inc-dec until 2020-01-01: <reason>"`
	n += 1 // @serenity-ignore use-inc-dec until 2020-01-01

	return n
}

// A comment with a wrong date counts, as if it had none.
func wrongDates(n int) int {
	n += 1 // @serenity-ignore use-inc-dec until 01/03/2027: another order // want `"01/03/2027" is not a day; "until" takes one as YYYY-MM-DD`

	n += 1 // @serenity-ignore use-inc-dec until 2027-02-29: not a leap year // want `"2027-02-29" is not a day; "until" takes one as YYYY-MM-DD`

	n += 1 // @serenity-ignore use-inc-dec until: no day // want `"" is not a day; "until" takes one as YYYY-MM-DD`

	n += 1 // @serenity-ignore use-inc-dec until the next release: no day either // want `"the next release" is not a day; "until" takes one as YYYY-MM-DD`

	// want `suppression has no reason; write one after a colon: "@serenity-ignore use-inc-dec until 9999-12-31: <reason>"`
	n += 1 // @serenity-ignore use-inc-dec until 9999-12-31 without a colon

	return n
}

// @serenity-ignore until 9999-12-31: no rule // want `suppression names no rule; write "@serenity-ignore <rule>: <reason>"`

// @serenity-ignore-start use-inc-dec: the date is at the end // want `suppression for rule "use-inc-dec" does not match any issue`

// @serenity-ignore-end use-inc-dec until 9999-12-31 // want `"@serenity-ignore-end" takes no date; write it in the "@serenity-ignore-start"`

// @serenity-ignore expired-suppression: impossible // want `"expired-suppression" cannot be suppressed`
