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
		Settings: []Setting{{
			Key: "allow", Example: `["*sql.DB"]`,
			Summary: "The types that can come before it, as the code writes them. Those of testing always can.",
		}},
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
		}, {
			Key: "allowIn", Example: `["^slog\\.", "^time\\.Sleep$"]`,
			Summary: "Regular expressions for the functions whose arguments need no name, such as time.Sleep.",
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
		ID:       NoRepeatedStringsID,
		Name:     "no-repeated-strings",
		Summary:  "Make constants of the strings that a file repeats.",
		Message:  "string %1 is in this file %m times; limit is %n, so make it a constant",
		Preset:   All,
		Defaults: RuleConfig{Max: new(uint16(2))},
		Settings: []Setting{
			{
				Key: "max",
				Summary: "How many times the functions of a file can have a string. Tests, formats, separators, map keys, " +
					"what a logger gets and strings shorter than 3 characters do not count.",
			},
			{
				Key: "allow", Example: `["application/json"]`,
				Summary: "The strings that a file can repeat.",
			},
			{
				Key: "allowIn", Example: `["^os\\.Getenv$"]`,
				Summary: "Regular expressions for the functions whose arguments do not count, such as os.Getenv.",
			},
		},
		Wrong: `
func start(job *Job) {
	if job.State == "running" {
		return
	}

	job.State = "running"
	notify(job, "running")
}`,
		Right: `
const running = "running"

func start(job *Job) {
	if job.State == running {
		return
	}

	job.State = running
	notify(job, running)
}`,
		Same:    []string{"revive add-constant"},
		Similar: []string{"goconst"},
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
		Summary: "Return something other than an error from a function whose name starts with Get.",
		Message: "function %1 is named like a getter and should return at least one non-error value",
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
	{
		ID:      NoUnusedReceiversID,
		Name:    "no-unused-receivers",
		Summary: "Leave out the name of a receiver that the method does not use.",
		Message: "receiver %1 is not used; leave out its name",
		Preset:  All,
		Fixes:   IssueFixableFlag,
		Settings: []Setting{{
			Key: "allow", Values: `check:"regexp"`, Example: `["^_"]`,
			Summary: "Regular expressions for the names that a receiver without a use can have, besides _.",
		}},
		Wrong: `
func (c *Client) Timeout() time.Duration {
	return 5 * time.Second
}`,
		Right: `
func (*Client) Timeout() time.Duration {
	return 5 * time.Second
}`,
		Same: []string{"revive unused-receiver"},
	},
	{
		ID:      NoFlagParamsID,
		Name:    "no-flag-params",
		Summary: "Write two functions instead of one whose bool parameter chooses between two bodies.",
		Message: "parameter %1 chooses between two bodies of %2; write a function for each",
		Preset:  All,
		Wrong: `
func show(users []User, short bool) {
	if short {
		for _, user := range users {
			fmt.Println(user.Name)
		}
	} else {
		for _, user := range users {
			fmt.Println(user.ID, user.Name, user.Email)
		}
	}
}`,
		Right: `
func show(users []User) {
	for _, user := range users {
		fmt.Println(user.ID, user.Name, user.Email)
	}
}

func showNames(users []User) {
	for _, user := range users {
		fmt.Println(user.Name)
	}
}`,
		Same: []string{"revive flag-parameter"},
	},
	{
		ID:      NoParamReassignID,
		Name:    "no-param-reassign",
		Summary: "Keep the value that the caller passes: put another one in a new variable, and not in the parameter.",
		Message: "this drops the value that the caller passes as %1" +
			"{, and nothing has read it yet; read it first, or use a new variable|; use a new variable}",
		Preset: Strict,
		Wrong: `
func handle(ctx context.Context, id int) error {
	ctx = context.Background()

	return load(ctx, id)
}`,
		Right: `
func handle(ctx context.Context, id int) error {
	return load(ctx, id)
}`,
		Same: []string{"revive modifies-parameter", "staticcheck SA4009"},
	},
	{
		ID:      NoDeepExitID,
		Name:    "no-deep-exit",
		Summary: "End the program in main or init only, and return an error everywhere else.",
		Message: "{only main and init should call %a, which can end the program; return an error|" +
			"only main and init should call %a, which ends the program when a flag is wrong; use flag.ContinueOnError}",
		Preset: All,
		Settings: []Setting{{
			Key: "allow", Values: `check:"regexp"`, Example: `["^fatal", "^usage$"]`,
			Summary: "Regular expressions for the names of other functions that can end the program.",
		}},
		Wrong: `
func load(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}

	return data
}`,
		Right: `
func load(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("load the config: %w", err)
	}

	return data, nil
}`,
		Same: []string{"revive deep-exit"},
	},
	{
		ID:      NoDeferredCallChainsID,
		Name:    "no-deferred-call-chains",
		Summary: "Do not defer what a call returns in the same line: the first call is not deferred.",
		Message: "only the last call of this chain is deferred[, and %a runs at once]; give the first one a line of its own",
		Preset:  All,
		Wrong: `
func load() {
	defer timed("load")()
}`,
		Right: `
func load() {
	stop := timed("load")
	defer stop()
}`,
		Same: []string{"revive defer"},
	},
	{
		ID:      NoExplicitGCID,
		Name:    "no-explicit-gc",
		Summary: "Let the runtime choose when to collect garbage.",
		Message: "runtime.GC blocks until all the garbage is collected; let the runtime choose when to do so",
		Preset:  All,
		Wrong: `
func handle(r Request) {
	process(r)
	runtime.GC()
}`,
		Right: `
func handle(r Request) {
	process(r)
}`,
		Same: []string{"revive call-to-gc"},
	},
	{
		ID:      NoInsecureURLsID,
		Name:    "no-insecure-urls",
		Summary: "Use https:// and wss:// for the servers that are not on this machine or its network.",
		Message: "anyone on the way can read and change what goes to %1; use %bs",
		Preset:  Strict,
		Settings: []Setting{{
			Key: "allow", Values: `check:"regexp"`, Example: `["^http://deb\\.debian\\.org/"]`,
			Summary: "Regular expressions for the URLs that can go without encryption.",
		}},
		Wrong: `
const api = "http://api.acme.com/v1"`,
		Right: `
const api = "https://api.acme.com/v1"`,
		Same: []string{"revive unsecure-url-scheme"},
	},
	{
		ID:      NoUncheckedTypeAssertionsID,
		Name:    "no-unchecked-type-assertions",
		Summary: "Ask whether a type assertion holds: without a second value, it panics when it does not.",
		Message: "{this panics when the value is not of type %a; use v, ok := x.(T)|" +
			"when the value is not of type %a, this goes on with a zero value; check the second one}",
		Preset: All,
		Settings: []Setting{{
			Key: "allow", Values: `enum:"_"`, Example: `["_"]`,
			Summary: "With \"_\", v, _ := x.(T) is a way to say that a zero value will do.",
		}},
		Wrong: `
func name(v any) string {
	return v.(string)
}`,
		Right: `
func name(v any) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("the name is a %T", v)
	}

	return s, nil
}`,
		Same:    []string{"revive unchecked-type-assertion"},
		Similar: []string{"forcetypeassert"},
	},
	{
		ID:      UseDecimalDatesID,
		Name:    "use-decimal-dates",
		Summary: "Write the numbers of a date in decimal digits, without a zero in front: that makes them octal.",
		Message: "{%a is %b in decimal digits; write it so|" +
			"%a is octal and means %b; write %b, or the digits without the zero|" +
			"%a needs no sign}",
		Preset: Strict,
		Fixes:  IssueFixableFlag,
		Wrong: `
var release = time.Date(2026, 010, 12, 0, 0, 0, 0, time.UTC)`,
		Right: `
var release = time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)`,
		Same: []string{"revive time-date"},
	},
	{
		ID:      UseCheapOperandFirstID,
		Name:    "use-cheap-operand-first",
		Summary: "Compare variables before calling a function that goes through a text or a list.",
		Message: "put %a before the call of %b, which it can save",
		Preset:  All,
		Wrong: `
func isFlag(arg string, done bool) bool {
	return strings.Contains(arg, "=") && !done
}`,
		Right: `
func isFlag(arg string, done bool) bool {
	return !done && strings.Contains(arg, "=")
}`,
		Same: []string{"revive optimize-operands-order"},
	},
	{
		ID:      UseFmtPrintID,
		Name:    "use-fmt-print",
		Summary: "Use fmt to print: print and println are for the runtime of Go, and may leave the language.",
		Message: "%a may leave the language; use %b(os.Stderr, ...)",
		Preset:  Strict,
		Fixes:   IssueFixableFlag | IssueUnsafeFixableFlag,
		Unsafe:  "fmt writes most values that are not a text, a whole number or a bool in another way",
		Wrong: `
func main() {
	println("listening on", addr)
}`,
		Right: `
func main() {
	fmt.Fprintln(os.Stderr, "listening on", addr)
}`,
		Same:    []string{"revive use-fmt-print"},
		Similar: []string{"forbidigo"},
	},
	{
		ID:      UseStringPatternsID,
		Name:    "use-string-patterns",
		Summary: "Give some functions only texts that look as your team agreed.",
		Message: "the text for %1 {is not as agreed: %b|has to match %b|must not match %b}",
		Settings: []Setting{{
			Key: "patterns",
			Summary: "A list of objects: \"in\" has the functions, \"pattern\" a regular expression that the text has to " +
				"match, \"not\" one that it must not match, and \"message\" what to say of another text. " +
				"The text is the first argument: fmt.Errorf[1] is about the second one, and mail.Send[0].Subject about a field.",
			Example: `[{ "in": "errors.New, fmt.Errorf", "pattern": "^[^A-Z]", "message": "start with a small letter" }]`,
		}},
		With: `{ "patterns": [{ "in": "slog.Info", "pattern": "^[a-z.]+$" }] }`,
		Wrong: `
func add(id int) {
	slog.Info("New user!", "id", id)
}`,
		Right: `
func add(id int) {
	slog.Info("user.created", "id", id)
}`,
		Same: []string{"revive string-format"},
	},
}
