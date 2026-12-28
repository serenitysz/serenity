package rules

var complexityRules = []RuleMetadata{
	{
		ID:       MaxCognitiveComplexityID,
		Name:     "max-cognitive-complexity",
		Summary:  "Split functions with nested and mixed conditions, which are hard to follow.",
		Message:  "function[ %1] has a cognitive complexity of %m; limit is %n",
		Preset:   All,
		Defaults: RuleConfig{Max: new(uint16(7))},
		Settings: []Setting{{
			Key: "max",
			Summary: "The highest number that a function can have. A loop, an if or a switch counts 1, and 1 more for " +
				"each other one that it is in.",
		}},
		Wrong: `
func total(orders []Order) (sum int) {
	for _, order := range orders {
		if order.Paid {
			if order.IsLocal || order.IsFree {
				sum += order.Price
			} else {
				sum += order.Price + shipping
			}
		}
	}

	return sum
}`,
		Right: `
func total(orders []Order) (sum int) {
	for _, order := range orders {
		if order.Paid {
			sum += cost(order)
		}
	}

	return sum
}

func cost(order Order) int {
	if order.IsLocal || order.IsFree {
		return order.Price
	}

	return order.Price + shipping
}`,
		Same: []string{"revive cognitive-complexity", "gocognit"},
	},
	{
		ID:       MaxCyclomaticComplexityID,
		Name:     "max-cyclomatic-complexity",
		Summary:  "Split functions with many paths, since each one needs a test.",
		Message:  "function[ %1] has a cyclomatic complexity of %m; limit is %n",
		Preset:   All,
		Defaults: RuleConfig{Max: new(uint16(10))},
		Settings: []Setting{{
			Key:     "max",
			Summary: "The most paths that a function can have: 1, and 1 more for each if, loop, case, && and ||.",
		}},
		With: `{ "max": 3 }`,
		Wrong: `
func status(code int) string {
	switch code {
	case 200:
		return "ok"
	case 404:
		return "not found"
	case 500:
		return "server error"
	}

	return "unknown"
}`,
		Right: `
var statuses = map[int]string{
	200: "ok",
	404: "not found",
	500: "server error",
}

func status(code int) string {
	if text, ok := statuses[code]; ok {
		return text
	}

	return "unknown"
}`,
		Same: []string{"revive cyclomatic", "gocyclo", "cyclop"},
	},
	{
		ID:       MaxExportedStructsID,
		Name:     "max-exported-structs",
		Summary:  "Split files with many exported structs by what these are about.",
		Message:  "file has %m exported structs; limit is %n",
		Preset:   All,
		Defaults: RuleConfig{Max: new(uint16(5))},
		Settings: []Setting{{Key: "max", Summary: "The most exported structs that a file can have."}},
		With:     `{ "max": 2 }`,
		Wrong: `
package shop

type Order struct{ Items []Item }

type Item struct{ Price int }

type Invoice struct{ Total int }`,
		Right: `
package shop

type Order struct{ Items []Item }

type Item struct{ Price int }`,
		Same: []string{"revive max-public-structs"},
	},
	{
		ID:       MaxFileLinesID,
		Name:     "max-file-lines",
		Summary:  "Split long files by what their parts are about.",
		Message:  "file has %m lines[ without %a]; limit is %n",
		Preset:   All,
		Defaults: RuleConfig{Max: new(uint16(500))},
		Settings: []Setting{
			{Key: "max", Summary: "The most lines that a file can have."},
			{
				Key: "skip", Values: `enum:"comments,blank-lines"`, Example: `["comments", "blank-lines"]`,
				Summary: "What does not count: \"comments\" for the lines with only a comment, and \"blank-lines\".",
			},
		},
		With: `{ "max": 6 }`,
		Wrong: `
package shop

type Order struct{ Items []Item }

func (o Order) Total() int { return sum(o.Items) }

type Item struct{ Price int }

func (i Item) IsFree() bool { return i.Price == 0 }`,
		Right: `
package shop

type Order struct{ Items []Item }

func (o Order) Total() int { return sum(o.Items) }`,
		Same: []string{"revive file-length-limit"},
	},
	{
		ID:       MaxFuncLinesID,
		Name:     "max-func-lines",
		Summary:  "Split long functions into steps with clear names.",
		Message:  "function[ %1] has %m lines[ without %b]; limit is %n",
		Preset:   All,
		Defaults: RuleConfig{Max: new(uint16(40))},
		Settings: []Setting{
			{Key: "max", Summary: "The most lines that a function can have."},
			{
				Key: "skip", Values: `enum:"comments,blank-lines"`, Example: `["comments", "blank-lines"]`,
				Summary: "The lines that do not count: those that only have \"comments\", and \"blank-lines\".",
			},
		},
		With: `{ "max": 4 }`,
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
		ID:       MaxFuncStatementsID,
		Name:     "max-func-statements",
		Summary:  "Split functions that do many things into steps with clear names.",
		Message:  "function[ %1] has %m statements; limit is %n",
		Preset:   All,
		Defaults: RuleConfig{Max: new(uint16(50))},
		Settings: []Setting{{Key: "max", Summary: "The most statements that a function can have."}},
		With:     `{ "max": 4 }`,
		Wrong: `
func signUp(user User) error {
	user.Name = strings.TrimSpace(user.Name)
	user.Email = strings.ToLower(user.Email)
	user.Created = time.Now()

	if err := save(user); err != nil {
		return err
	}

	return welcome(user)
}`,
		Right: `
func signUp(user User) error {
	if err := save(clean(user)); err != nil {
		return err
	}

	return welcome(user)
}

func clean(user User) User {
	user.Name = strings.TrimSpace(user.Name)
	user.Email = strings.ToLower(user.Email)
	user.Created = time.Now()

	return user
}`,
		Same: []string{"revive function-length", "funlen"},
	},
	{
		ID:       MaxLineLengthID,
		Name:     "max-line-length",
		Summary:  "Wrap long lines, so that they fit in reviews and split panes.",
		Message:  "line has %m characters; limit is %n",
		Preset:   All,
		Defaults: RuleConfig{Max: new(uint16(80)), TabWidth: new(uint16(1))},
		Settings: []Setting{
			{Key: "max", Summary: "The most characters that a line can have."},
			{Key: "tabWidth", Summary: "How many characters a tab counts as."},
			{
				Key: "allow", Values: `check:"regexp"`, Example: `["https?://"]`,
				Summary: "Regular expressions for the lines that can be longer, besides imports, directives and " +
					"comments with a URL that fits in no line.",
			},
		},
		With: `{ "max": 40 }`,
		Wrong: `
func send(ctx context.Context, to, subject string) error`,
		Right: `
func send(
	ctx context.Context,
	to, subject string,
) error`,
		Same: []string{"revive line-length-limit", "lll"},
	},
	{
		ID:       MaxNestingID,
		Name:     "max-nesting",
		Summary:  "Return early, or move code to a function, instead of nesting control flow deeply.",
		Message:  "control flow is nested too deeply; limit is %n, so return early or move this to a function",
		Preset:   All,
		Defaults: RuleConfig{Max: new(uint16(5))},
		Settings: []Setting{{Key: "max", Summary: "The most levels of if, for, switch and select in a function."}},
		With:     `{ "max": 3 }`,
		Wrong: `
func unread(boxes []Box) (count int) {
	for _, box := range boxes {
		if box.IsOpen {
			for _, mail := range box.Mails {
				if !mail.IsRead {
					count++
				}
			}
		}
	}

	return count
}`,
		Right: `
func unread(boxes []Box) (count int) {
	for _, box := range boxes {
		if !box.IsOpen {
			continue
		}

		for _, mail := range box.Mails {
			if !mail.IsRead {
				count++
			}
		}
	}

	return count
}`,
		Same:    []string{"revive max-control-nesting"},
		Similar: []string{"nestif"},
	},
	{
		ID:       MaxResultsID,
		Name:     "max-results",
		Summary:  "Return a struct when a function has many results.",
		Message:  "function[ %1] has %m results; limit is %n",
		Preset:   All,
		Defaults: RuleConfig{Max: new(uint16(3))},
		Settings: []Setting{{Key: "max", Summary: "The most results that a function can have."}},
		Wrong: `
func find(id int) (name, email string, age int, err error)`,
		Right: `
type User struct {
	Name, Email string
	Age         int
}

func find(id int) (User, error)`,
		Same: []string{"revive function-result-limit", "gocritic tooManyResultsChecker"},
	},
	{
		ID:       MinCommentDensityID,
		Name:     "min-comment-density",
		Summary:  "Write comments in files that have few of them.",
		Message:  "comment density is %m percent; at least %n expected",
		Comments: true,
		Settings: []Setting{{
			Key: "min", Example: "10",
			Summary: "The lowest percentage of the lines of a file that have a comment. Blank lines do not count.",
		}},
		With: `{ "min": 10 }`,
		Wrong: `
package shop

func discount(order Order) int {
	if order.Age > 365 {
		return 20
	}

	return 0
}`,
		Right: `
package shop

// discount returns the percentage to take off the price.
// Only orders of more than a year ago have one.
func discount(order Order) int {
	if order.Age > 365 {
		return 20
	}

	return 0
}`,
		Same: []string{"revive comments-density"},
	},
}
