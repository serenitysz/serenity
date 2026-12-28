package rules

var practiceRules = []RuleMetadata{
	{
		ID:       NoDeferInLoopID,
		Name:     "no-defer-in-loop",
		Summary:  "Do not defer inside a loop: the calls only run when the function returns, not after each turn.",
		Message:  "avoid defer inside loops[ in function %1]",
		Preset:   Recommended,
		Defaults: RuleConfig{Severity: "error"},
		Wrong: `
func scanAll(paths []string) error {
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()

		scan(f)
	}

	return nil
}`,
		Right: `
func scanAll(paths []string) error {
	for _, path := range paths {
		if err := scanFile(path); err != nil {
			return err
		}
	}

	return nil
}

func scanFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	return scan(f)
}`,
		Same: []string{"revive defer", "gocritic deferInLoop"},
	},
	{
		ID:      UseContextFirstID,
		Name:    "use-context-first",
		Summary: "Put context.Context first among the parameters, as the standard library does.",
		Message: "parameter[ %1][ #%n] in function %2 has type context.Context and must be the first parameter",
		Preset:  Recommended,
		Fixes:   IssueUnsafeFixableFlag,
		Unsafe:  "nothing updates the callers",
		Wrong: `
func Load(id int, ctx context.Context) error`,
		Right: `
func Load(ctx context.Context, id int) error`,
		Same: []string{"revive context-as-argument"},
	},
	{
		ID:       NoBareReturnsID,
		Name:     "no-bare-returns",
		Summary:  "Write the values of each return, even when the results have names.",
		Message:  "avoid bare returns[ in function %1]",
		Preset:   Recommended,
		Defaults: RuleConfig{Severity: "error"},
		Settings: []Setting{{
			Key: "max", Example: "30",
			Summary: "The most lines of a function that can have bare returns. Without it, none can.",
		}},
		Wrong: `
func split(n int) (a, b int) {
	a = n / 2
	b = n - a

	return
}`,
		Right: `
func split(n int) (a, b int) {
	a = n / 2
	b = n - a

	return a, b
}`,
		Same: []string{"revive bare-return", "nakedret"},
	},
	{
		ID:      NoMagicNumbersID,
		Name:    "no-magic-numbers",
		Summary: "Give numbers a name that says what they mean.",
		Message: "extract magic number %1 into a named constant[ in function %2]",
		Preset:  All,
		Settings: []Setting{{
			Key: "allow", Values: `check:"number"`, Example: "[10, 100]",
			Summary: "The numbers that need no name, besides 0 and 1.",
		}},
		Wrong: `
func connect() error {
	return retry(5)
}`,
		Right: `
const maxAttempts = 5

func connect() error {
	return retry(maxAttempts)
}`,
		Same: []string{"revive add-constant", "mnd"},
	},
	{
		ID:      UseSliceCapacityID,
		Name:    "use-slice-capacity",
		Summary: "Create a slice with its final capacity when a loop appends one element per turn.",
		Message: "provide slice capacity when initializing %1[ in function %2]",
		Preset:  Recommended,
		Fixes:   IssueFixableFlag | IssueUnsafeFixableFlag,
		Unsafe:  "a slice declared with var is no longer nil when the loop does not run",
		Wrong: `
func names(users []User) []string {
	all := []string{}
	for _, user := range users {
		all = append(all, user.Name)
	}

	return all
}`,
		Right: `
func names(users []User) []string {
	all := make([]string, 0, len(users))
	for _, user := range users {
		all = append(all, user.Name)
	}

	return all
}`,
		Similar: []string{"prealloc"},
	},
	{
		ID:       MaxParamsID,
		Name:     "max-params",
		Summary:  "Group parameters in a struct when a function takes too many.",
		Message:  "function[ %1] has %m parameters; limit is %n",
		Preset:   Recommended,
		Defaults: RuleConfig{Max: new(uint16(5))},
		Settings: []Setting{{Key: "max", Summary: "The most parameters that a function can have."}},
		Wrong: `
func Draw(x, y, w, h int, color string, fill bool)`,
		Right: `
type Rect struct{ X, Y, W, H int }

func Draw(r Rect, color string, fill bool)`,
		Same: []string{"revive argument-limit"},
	},
	{
		ID:      NoEmptyStructsID,
		Name:    "no-empty-structs",
		Summary: "Question named types that hold no data.",
		Message: "struct %1 is empty; add fields or use an explicit marker type",
		Preset:  Recommended,
		Wrong: `
type Config struct{}`,
		Right: `
type Config struct {
	Timeout time.Duration
}`,
	},
	{
		ID:      UseConstID,
		Name:    "use-const",
		Summary: "Declare a value as a constant when nothing changes it.",
		Message: "replace variable %1 with a constant[ in function %2]",
		Preset:  Recommended,
		Wrong: `
var region = "eu-west-1"`,
		Right: `
const region = "eu-west-1"`,
	},
	{
		ID:      UseGetterReturnID,
		Name:    "use-getter-return",
		Summary: "Return something other than an error from a function named Get.",
		Message: `function %1 starts with "Get" and should return at least one non-error value`,
		Preset:  Strict,
		Wrong: `
func GetUser(id int) error`,
		Right: `
func GetUser(id int) (*User, error)`,
		Same: []string{"revive get-return"},
	},
	{
		ID:      NoUnexportedReturnsID,
		Name:    "no-unexported-returns",
		Summary: "Return types that callers can name from exported functions.",
		Message: "%1 is exported, but returns %2, a type that its callers cannot name",
		Preset:  Strict,
		Wrong: `
type client struct{ url string }

func NewClient(url string) *client {
	return &client{url: url}
}`,
		Right: `
type Client struct{ url string }

func NewClient(url string) *Client {
	return &Client{url: url}
}`,
		Same: []string{"revive unexported-return"},
	},
	{
		ID:      NoUnusedParamsID,
		Name:    "no-unused-params",
		Summary: "Remove the parameters that a function does not use, or call them _ when its type asks for them.",
		Message: "parameter %1 is not used; remove it, or call it _",
		Preset:  Strict,
		Settings: []Setting{{
			Key: "allow", Values: `check:"regexp"`, Example: `["^_"]`,
			Summary: "Regular expressions for the names that a parameter without a use can have, besides _.",
		}},
		Wrong: `
func area(width, height int) int {
	return width * width
}`,
		Right: `
func area(width, height int) int {
	return width * height
}`,
		Same:    []string{"revive unused-parameter"},
		Similar: []string{"unparam"},
	},
}
