package rules

var alwaysOn = []RuleMetadata{
	{
		ID:      UnusedSuppressionID,
		Name:    "unused-suppression",
		Summary: "Delete a comment that ignores a rule without issues there.",
		Message: "suppression for rule %1 does not match any issue",
	},
	{
		ID:      ExpiredSuppressionID,
		Name:    "expired-suppression",
		Summary: "Fix what a comment ignores once the last day that it gives is over, or write a later one.",
		Message: "suppression was only until %a; fix what it hides, or write a later date",
	},
	{
		ID:      InvalidSuppressionID,
		Name:    "invalid-suppression",
		Summary: "Fix a comment for Serenity with a mistake: it ignores nothing, has no reason, or go doc shows it.",
		Message: "%a",
		Fixes:   IssueFixableFlag,
	},
	{
		ID:      ParseErrorID,
		Name:    "parse-error",
		Summary: "Fix the syntax of the file: no rule can check it before.",
		Message: "%a; the file was not linted",
	},
}
