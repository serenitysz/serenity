package migrate

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// The names of the linters.
const (
	revive   = "revive"
	golangci = "golangci-lint"
)

// What Revive does when a config does not say.
const (
	reviveMaxParams     = 8
	reviveMaxStatements = 50
	reviveMaxFuncLines  = 75
	reviveMaxLineLength = 80
	reviveConfidence    = 0.8
	// capitalConfidence is how sure Revive is that an error message should not start with a capital.
	capitalConfidence = 0.6
)

// endLines are the lines of a function that other linters do not count: the first and the last one.
const endLines = 2

// reviveConfig is a config of Revive. It takes the keys in any spelling, so they come without dashes.
type reviveConfig struct {
	Severity               string
	Confidence             float64
	ErrorCode, WarningCode int
	EnableAllRules         bool
	EnableDefaultRules     bool
	IgnoreGeneratedHeader  bool
	Exclude                []string
	Rule                   map[string]reviveRule // of a file
	Rules                  []reviveRule          // of the settings of golangci-lint
}

type reviveRule struct {
	Name, Severity string
	Disabled       bool
	Exclude        []string
	Arguments      []any
}

// reviveDefaults returns the rules that Revive runs without a config.
func reviveDefaults() []string {
	return strings.Fields(`blank-imports context-as-argument context-keys-type dot-imports
		empty-block error-naming error-return error-strings errorf exported increment-decrement
		indent-error-flow package-comments range receiver-naming redefines-builtin-id superfluous-else
		time-naming unexported-return unreachable-code unused-parameter var-declaration var-naming`)
}

// reviveFile adds what a config file of Revive has, or what it does without one.
func (p *plan) reviveFile(tree map[string]any, none bool) error {
	cfg := reviveConfig{EnableDefaultRules: none}

	if err := p.decode(withoutDashes(tree), &cfg); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: the caller names the file
	}

	p.revive(&cfg, "warning")

	for _, text := range cfg.Exclude {
		dir, below := strings.CutSuffix(strings.TrimPrefix(text, "./"), "...")
		if expr := "^" + regexp.QuoteMeta(dir); below {
			p.exclude = append(p.exclude, p.filter(text, expr))
		} else {
			p.exclude = append(p.exclude, p.filter(text, expr+"$"))
		}
	}

	if cfg.IgnoreGeneratedHeader {
		p.files.Generated = rules.GeneratedLint
	}

	switch {
	case cfg.WarningCode != 0:
	case cfg.ErrorCode != 0:
		p.issues.FailOn = "error"
	default:
		p.note("exit code", "Revive exits with 0 even with issues; to keep that, set issues.failOn to never")
	}

	return nil
}

// revive adds the rules that a config of Revive has on. severity is that of a rule without one.
func (p *plan) revive(cfg *reviveConfig, severity string) {
	set := map[string]reviveRule{}
	maps.Copy(set, cfg.Rule)

	for _, rule := range cfg.Rules {
		set[rule.Name] = rule
	}

	if cfg.EnableAllRules {
		p.others = p.others || !p.inside
		if p.inside {
			p.unmatched = append(p.unmatched, revive)
		}
	}

	for _, name := range on(cfg) {
		if _, ok := set[name]; !ok {
			set[name] = reviveRule{}
		}
	}

	for _, name := range slices.Sorted(maps.Keys(set)) {
		rule, from := set[name], revive+" "+strings.Replace(name, "imports-blacklist", "imports-blocklist", 1)
		if rule.Disabled {
			p.turnOff(from)
			continue
		}

		it := newItem(from, severityOf(rule.Severity, cfg.Severity, severity))
		for _, text := range rule.Exclude {
			it.except = append(it.except, p.reviveFilter(text))
		}

		// staticcheck finds the capital letters too.
		if name == "error-strings" && cmp.Or(cfg.Confidence, reviveConfidence) > capitalConfidence && !p.has("ST1005") {
			p.note(from, "here it also finds a capital letter at the start")
		}

		if from == "revive imports-blocklist" {
			p.blocklist(it, rule.Arguments)
		} else {
			some := p.reviveRule(&it, name, rule.Arguments)
			p.add(it, some)
		}
	}
}

// on returns the rules that a config of Revive turns on without naming them. Of all rules, those with
// an equivalent here are enough.
func on(cfg *reviveConfig) []string {
	switch {
	case cfg.EnableAllRules:
		return slices.Concat(reviveDefaults(), equivalents(revive+" "))
	case cfg.EnableDefaultRules:
		return reviveDefaults()
	default:
		return nil
	}
}

// equivalents returns the rules of other linters whose equivalent is known, by what their names
// start with.
func equivalents(prefix string) (names []string) {
	for _, name := range rules.LintRules() {
		for _, other := range slices.Concat(rules.RuleNamed(name).Same, rules.RuleNamed(name).Similar) {
			if rest, ok := strings.CutPrefix(other, prefix); ok {
				names = append(names, rest)
			}
		}
	}

	return names
}

// reviveFilter returns the files that an exclude of a rule is about: ~ starts a regular expression,
// and TEST means tests.
func (p *plan) reviveFilter(text string) *filter {
	if text == "TEST" {
		return testFiles
	}

	expr, isExpr := strings.CutPrefix(text, "~")

	switch {
	case isExpr:
	case text == "*":
		expr = ""
	default:
		expr = globExpr(strings.ReplaceAll(text, "**/", "**")) // there, **/a.go also has ba.go
	}

	f := p.filter(text, expr)
	f.absolute = p.inside

	return f
}

// reviveRule sets what a rule of Revive has with some arguments. It returns false when they leave
// nothing that a rule here does.
func (p *plan) reviveRule(it *item, name string, args []any) bool {
	set, options := &it.set, optionsOf(args)

	switch name {
	case "argument-limit":
		set.Max = limit(whole(argument(args, 0), reviveMaxParams))
	case "function-length":
		statements := whole(argument(args, 0), reviveMaxStatements)
		return p.functionLength(it, whole(argument(args, 1), reviveMaxFuncLines), statements)
	case "line-length-limit":
		set.Max = limit(whole(options["max"], whole(argument(args, 0), reviveMaxLineLength)))
		p.note(it.from, "a tab counts as 4 characters there, and as 1 here")

		if options["excludes"] != nil {
			p.note(it.from, "its excludes have no equivalent")
		}
	case "error-strings":
		if len(args) > 0 {
			p.note(it.from, "its other functions are not looked at here")
		}
	case "add-constant":
		set.Allow = numbers(options["allowints"], options["allowfloats"])
		p.note(it.from, "it also finds repeated strings, which no rule here does")

		if options["ignorefuncs"] != nil {
			p.note(it.from, "the numbers in the calls of its ignore-funcs count here")
		}
	case "receiver-naming":
		if options["maxlength"] == nil {
			return false
		}

		set.Max = limit(whole(options["maxlength"], 0))
		p.note(it.from, "it also wants one receiver name per type, which no rule here does")
	case "defer":
		all, _ := argument(args, 0).([]any)
		if all = slices.Concat(all, args[min(1, len(args)):]); len(args) > 0 && !slices.Contains(all, any("loop")) {
			return false
		}
	case "import-alias-naming":
		return p.aliasPattern(it, args, options)
	case "context-as-argument":
		for typ := range strings.SplitSeq(text(options["allowtypesbefore"]), ",") {
			if name := strings.TrimPrefix(typ, "*"); name != "" && !strings.HasPrefix(name, "testing.") {
				p.note(it.from, "%s cannot come before the context here", typ)
			}
		}
	case "dot-imports":
		if options["allowedpackages"] != nil {
			p.note(it.from, "its allowed-packages are not allowed here")
		}
	}

	return true
}

func (p *plan) functionLength(it *item, lines, statements int) bool {
	if lines <= 0 {
		return false
	}

	if statements > 0 {
		p.note(it.from, "its limit of %d statements has no equivalent", statements)
	}

	it.set.Max = limit(lines + endLines)

	return true
}

func (p *plan) aliasPattern(it *item, args []any, options map[string]any) bool {
	allow, deny := text(options["allowregex"]), text(options["denyregex"])
	if allow == "" {
		allow = text(argument(args, 0))
	}

	if deny != "" {
		if allow == "" {
			return false
		}

		p.note(it.from, "its deny-regex has no equivalent")
	}

	it.set.Pattern = allow

	return true
}

// blocklist adds the imports that Revive blocks: paths, or a map with the files that they are for.
func (p *plan) blocklist(it item, args []any) {
	blocked := rules.Imports{}

	for _, arg := range args {
		options := optionsOf([]any{arg})

		packages, _ := options["packages"].([]any)
		if len(options) == 0 {
			p.blockPath(it.from, blocked, reviveImport(arg), "")
			continue
		}

		some, only := rules.Imports{}, it
		for _, path := range packages {
			p.blockPath(it.from, some, reviveImport(path), "")
		}

		paths, _ := options["paths"].([]any)
		for _, path := range paths {
			only.only = append(only.only, p.reviveFilter(text(path)))
		}

		p.block(only, some)
	}

	if len(blocked) > 0 || len(args) == 0 {
		p.block(it, blocked)
	}
}

// reviveImport returns an import path as it is here: Revive writes those below one with **.
func reviveImport(path any) string {
	if start, below := strings.CutSuffix(text(path), "/**"); below {
		return start + rules.Below
	}

	return text(path)
}

// blockPath adds an import path to those that are blocked, unless it is one that no config here has.
func (p *plan) blockPath(from string, blocked rules.Imports, path, message string) {
	if err := rules.ValidateImport(path); err != nil || strings.HasPrefix(path, "$") {
		p.note(from, "%s cannot be blocked here", path)
		return
	}

	blocked[path] = strings.Join(strings.Fields(message), " ")
}

// optionsOf returns the options of a rule that has them in a map, by their keys without dashes and
// in lower case: Revive takes any spelling.
func optionsOf(args []any) map[string]any {
	options := map[string]any{}
	given, _ := argument(args, 0).(map[string]any)

	for key, value := range given {
		options[strings.ToLower(strings.ReplaceAll(key, "-", ""))] = value
	}

	return options
}

// argument returns an argument of a rule, or nil when there are not so many.
func argument(args []any, i int) any {
	if i < len(args) {
		return args[i]
	}

	return nil
}

// text returns a value that is a string, or "".
func text(value any) string {
	s, _ := value.(string)
	return s
}

// whole returns a value that is a number, or the one to use without it.
func whole(value any, without int) int {
	if n, ok := value.(float64); ok {
		return int(n)
	}

	return without
}

// numbers returns the numbers among some values but 0 and 1, which are always fine here. A string can
// have several literals.
func numbers(values ...any) (all []float64) {
	for _, value := range values {
		if value == nil {
			continue
		}

		for literal := range strings.SplitSeq(fmt.Sprint(value), ",") {
			n, ok := rules.NumberValue(&ast.BasicLit{Kind: token.INT, Value: strings.TrimSpace(literal)})
			if ok && n > 0 && n != 1 {
				all = append(all, n)
			}
		}
	}

	slices.Sort(all)

	return slices.Compact(all)
}
