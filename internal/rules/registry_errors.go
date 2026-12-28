package rules

var errorRules = []RuleMetadata{
	{
		ID:      UseErrorStringFormatID,
		Name:    "use-error-string-format",
		Summary: "Start error messages in lower case and end them without punctuation, to read well inside longer ones.",
		Message: "error message %1[ in function %2]" +
			"{ should start with a lowercase letter and should not end with punctuation or a newline" +
			"| should start with a lowercase letter| should not end with punctuation or a newline}",
		Preset: Strict,
		Fixes:  IssueFixableFlag,
		Settings: []Setting{{
			Key: "functions", Example: `["status.Error"]`,
			Summary: "Other functions that take the message of an error, as the code calls them. Those of errors, " +
				"fmt and github.com/pkg/errors always count.",
		}},
		Wrong: `
func parse(token string) error {
	return errors.New("Invalid token.")
}`,
		Right: `
func parse(token string) error {
	return errors.New("invalid token")
}`,
		Same: []string{"revive error-strings", "staticcheck ST1005"},
	},
	{
		ID:      NoUnwrappedErrorsID,
		Name:    "no-unwrapped-errors",
		Summary: "Wrap an error with fmt.Errorf and %w before returning it, so that its message can say where it came from.",
		Message: "error[ value %1][ in function %2] should be wrapped before it is returned",
		Preset:  Strict,
		Fixes:   IssueUnsafeFixableFlag,
		Unsafe:  "a wrapped error is no longer equal to the original, only errors.Is and errors.As find it",
		Wrong: `
func save(user User) error {
	if err := db.Insert(user); err != nil {
		return err
	}

	return nil
}`,
		Right: `
func save(user User) error {
	if err := db.Insert(user); err != nil {
		return fmt.Errorf("save user: %w", err)
	}

	return nil
}`,
		Similar: []string{"wrapcheck"},
	},
	{
		ID:      UseErrorLastID,
		Name:    "use-error-last",
		Summary: "Return an error after the other results, where callers look for it.",
		Message: "function %1 should return its error last",
		Preset:  Strict,
		Wrong: `
func Open(path string) (error, *File)`,
		Right: `
func Open(path string) (*File, error)`,
		Same: []string{"revive error-return", "staticcheck ST1008"},
	},
	{
		ID:      UseErrorfID,
		Name:    "use-errorf",
		Summary: "Use fmt.Errorf, or the Errorf of a test, instead of formatting the message first.",
		Message: "use %a(...) instead of %b(fmt.Sprintf(...))",
		Preset:  Strict,
		Fixes:   IssueFixableFlag,
		Wrong: `
func missing(id int) error {
	return errors.New(fmt.Sprintf("no user %d", id))
}`,
		Right: `
func missing(id int) error {
	return fmt.Errorf("no user %d", id)
}`,
		Same: []string{"revive errorf", "staticcheck S1028"},
	},
	{
		ID:      NoRedundantIfReturnID,
		Name:    "no-redundant-if-return",
		Summary: "Return the error of the last call as it is, instead of looking whether there is one.",
		Message: "the error[ of %a] is nil when nothing went wrong, so return it without this if",
		Preset:  Strict,
		Fixes:   IssueFixableFlag | IssueUnsafeFixableFlag,
		Unsafe:  "a call that returns a pointer would give an error that is not nil, even when the pointer is",
		Wrong: `
func flush(w *Writer) error {
	if err := w.Flush(); err != nil {
		return err
	}

	return nil
}`,
		Right: `
func flush(w *Writer) error {
	return w.Flush()
}`,
		Same: []string{"revive if-return"},
	},
	{
		ID:      UseErrorsNewID,
		Name:    "use-errors-new",
		Summary: "Use errors.New for a message that has nothing to format.",
		Message: "use errors.New instead of %a: the message has nothing to format",
		Preset:  Strict,
		Fixes:   IssueFixableFlag,
		Wrong: `
func check(name string) error {
	if name == "" {
		return fmt.Errorf("a user needs a name")
	}

	return nil
}`,
		Right: `
func check(name string) error {
	if name == "" {
		return errors.New("a user needs a name")
	}

	return nil
}`,
		Same:    []string{"revive use-errors-new", "revive unnecessary-format"},
		Similar: []string{"perfsprint"},
	},
}
