package migrate

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"maps"
	"regexp"
	"slices"
	"strconv"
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
	reviveMaxCognitive  = 7
	reviveMaxCyclomatic = 10
	reviveMaxFuncLines  = 75
	reviveMaxLineLength = 80
	reviveMaxNesting    = 5
	reviveMaxParams     = 8
	reviveMaxResults    = 3
	reviveMaxStatements = 50
	reviveMaxStrings    = 2
	reviveMaxStructs    = 5
	reviveConfidence    = 0.8
	// capitalConfidence is how sure Revive is that an error message should not start with a capital.
	capitalConfidence = 0.6
	// operandsConfidence is how sure it is that the operands of a condition can change places.
	operandsConfidence = 0.3
	// reviveShortIf is how many statements an if can have before allow-jump asks to leave early.
	reviveShortIf = 2
)

// reviveLimits has the rules whose only argument is a limit.
var reviveLimits = map[string]int{
	"argument-limit":        reviveMaxParams,
	"cognitive-complexity":  reviveMaxCognitive,
	"cyclomatic":            reviveMaxCyclomatic,
	"function-result-limit": reviveMaxResults,
	"max-control-nesting":   reviveMaxNesting,
	"max-public-structs":    reviveMaxStructs,
}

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
	if cfg.EnableAllRules {
		p.others = p.others || !p.inside
		if p.inside {
			p.unmatched = append(p.unmatched, revive)
		}
	}

	set := cfg.rules()
	p.identicalBranches(set)

	for _, name := range slices.Sorted(maps.Keys(set)) {
		rule, from := set[name], revive+" "+strings.Replace(name, "imports-blacklist", "imports-blocklist", 1)
		if rule.Disabled {
			p.turnOff(from)
			continue
		}

		if idle(from, rule.Arguments) {
			continue
		}

		if why := missing(name); why != "" {
			p.note(from, "%s", why)

			if why == sinceGo22 {
				continue
			}
		}

		it := newItem(from, severityOf(rule.Severity, cfg.Severity, severity))
		for _, text := range rule.Exclude {
			it.except = append(it.except, p.reviveFilter(text))
		}

		confidence := cmp.Or(cfg.Confidence, reviveConfidence)

		// staticcheck finds the capital letters too.
		if name == "error-strings" && confidence > capitalConfidence && !p.has("ST1005") {
			p.note(from, "here it also finds a capital letter at the start")
		}

		if name == "optimize-operands-order" && confidence > operandsConfidence {
			p.note(from, "Revive only shows it with a confidence of 0.3 or less")
		}

		if from == "revive imports-blocklist" {
			p.blocklist(it, rule.Arguments)
		} else {
			p.add(it, func(it *item) bool { return p.reviveRule(it, name, rule.Arguments) })
		}
	}
}

// rules returns the rules that a config of Revive names or has on.
func (c *reviveConfig) rules() map[string]reviveRule {
	set := map[string]reviveRule{}
	maps.Copy(set, c.Rule)

	for _, rule := range c.Rules {
		set[rule.Name] = rule
	}

	for _, name := range on(c) {
		if _, ok := set[name]; !ok {
			set[name] = reviveRule{}
		}
	}

	return set
}

// identicalBranches prepares the rules about branches that do the same. They are one here, and what the
// one about switch accepts must not get lost when another one is on.
func (p *plan) identicalBranches(set map[string]reviveRule) {
	cases, found := set["identical-switch-branches"]

	for _, name := range []string{"identical-branches", "identical-ifelseif-branches"} {
		rule, ok := set[name]
		if !ok || rule.Disabled {
			continue
		}

		rule.Arguments = cases.Arguments
		set[name] = rule

		if !found || cases.Disabled {
			p.note(revive+" "+name, "here it also finds the cases of a switch that do the same")
		}
	}
}

const (
	needsTypes = "it needs the types of the code, which Serenity does not look at"
	sinceGo22  = "since Go 1.22 each turn of a loop has its own variables, so it finds nothing"
	// countsDefault is about cyclomatic complexity.
	countsDefault = "a default counts there, and not here"

	// codeIsFine is about comments without a space at the start.
	codeIsFine = "code that is commented out is fine here"
)

// idle reports whether a rule of Revive checks nothing, since only its arguments say what it looks for.
func idle(from string, args []any) bool {
	switch from {
	case revive + " comments-density":
		return whole(argument(args, 0), 0) == 0
	case revive + " file-header":
		return text(argument(args, 0)) == ""
	case revive + " file-length-limit":
		return whole(optionsOf(args)["max"], 0) == 0
	}

	same, _ := replacing(from) // the rule here for it also does nothing without a setting

	return len(args) == 0 && len(same) > 0 && same[0].Needs() != ""
}

// missing says why no rule here does what one of Revive does, or returns "" when one does or may come.
func missing(name string) string {
	switch name {
	case "inefficient-map-lookup", "redundant-var-decl":
		return needsTypes
	case "string-of-int":
		return needsTypes + "; go vet finds the same"
	case "time-equal":
		return needsTypes + "; staticcheck finds the same (QF1009)"
	case "unclosed-http-body":
		return needsTypes + "; bodyclose finds the same"
	case "unhandled-error":
		return needsTypes + "; errcheck finds the same"
	case "range-val-address", "range-val-in-closure":
		return sinceGo22
	default:
		return ""
	}
}

// on returns the rules that a config of Revive turns on without naming them. Of all rules, those with
// an equivalent here are enough, and those that can say why they have none.
func on(cfg *reviveConfig) []string {
	switch {
	case cfg.EnableAllRules:
		return slices.Concat(reviveDefaults(), equivalents(revive+" "), []string{
			"inefficient-map-lookup", "range-val-address", "range-val-in-closure", "redundant-var-decl",
			"string-of-int", "time-equal", "unclosed-http-body", "unhandled-error",
		})
	case cfg.EnableDefaultRules:
		return reviveDefaults()
	default:
		return nil
	}
}

// equivalents returns the rules of other linters whose equivalent is known, by what their names
// start with.
func equivalents(prefix string) (names []string) {
	for _, rule := range rules.AllRules() {
		for _, other := range slices.Concat(rule.Same, rule.Similar) {
			if rest, ok := strings.CutPrefix(other, prefix); ok {
				names = append(names, rest)
			}
		}
	}

	slices.Sort(names)

	return slices.Compact(names)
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
//
// @serenity-ignore max-func-lines: it has one case per rule
func (p *plan) reviveRule(it *item, name string, args []any) bool {
	set, options := &it.set, optionsOf(args)

	if usual, is := reviveLimits[name]; is {
		set.Max = limit(whole(argument(args, 0), usual))
	}

	switch name {
	case "cognitive-complexity":
		p.note(it.from, "the numbers here are those of gocognit, which are often higher")
	case "cyclomatic":
		p.note(it.from, countsDefault)
	case "file-length-limit":
		set.Max = limit(whole(options["max"], 0))

		for _, lines := range []string{"comments", "blank-lines"} {
			if options["skip"+strings.ReplaceAll(lines, "-", "")] == true {
				set.Skip = append(set.Skip, lines)
			}
		}
	case "comments-density":
		set.Min = limit(whole(argument(args, 0), 0))
		p.note(it.from, "it compares comments with statements there, and with lines here")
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
		if it.rule == "no-repeated-strings" {
			p.repeatedStrings(it, options)
		} else {
			set.Allow = numbers(options["allowints"], options["allowfloats"])

			if options["ignorefuncs"] != nil {
				p.note(it.from, "the numbers in the calls of its ignore-funcs count here")
			}
		}
	case "receiver-naming":
		if it.rule == "max-receiver-name-length" {
			set.Max = limit(whole(options["maxlength"], 0))
			return options["maxlength"] != nil
		}
	case "exported":
		return documented(it, args)
	case "var-naming":
		return p.varNaming(it, args)
	case "unused-parameter":
		if allow := text(options["allowregex"]); allow != "" {
			set.Allow = []any{allow}
		}
	case "superfluous-else", "indent-error-flow", "early-return":
		if slices.Contains(flags(args), "preservescope") {
			set.KeepScope = new(true)
		}

		if name == "early-return" && slices.Contains(flags(args), "allowjump") {
			set.Max = limit(reviveShortIf)
			p.note(it.from, "its allow-jump counts statements and max counts lines, and it also looks at the end of a case")
		}
	case "enforce-switch-style":
		allows := map[string]string{"use-switch-default": "allownodefault", "use-default-last": "allowdefaultnotlast"}
		return !slices.Contains(flags(args), allows[it.rule])
	case "defer":
		return p.deferred(it, args)
	case "identical-branches", "identical-ifelseif-branches", "identical-switch-branches":
		if options["allowidenticaldefault"] == true {
			set.Allow = []any{"default"}
		}
	case "struct-tag":
		p.structTag(it, args)
	case "unchecked-type-assertion":
		if options["acceptignoredassertionresult"] == true {
			set.Allow = []any{"_"}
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
	case "package-naming":
		return packageNaming(it, options)
	case "package-directory-mismatch":
		folders, _ := options["ignoredirectories"].([]any)
		set.Allow = unlessEmpty(folders)
	case "confusing-naming":
		p.note(it.from, "names such as Close and close are fine here")
	case "comment-spacings":
		set.Allow = unlessEmpty(args)
		p.note(it.from, codeIsFine)
	case "filename-format":
		set.Pattern = text(argument(args, 0))
	case "file-header":
		// It looks for the pattern in the comment without its marks and line ends.
		set.Pattern = startOfText.ReplaceAllString(text(argument(args, 0)), `${1}^(//|/\*)`)
		p.note(it.from, "the pattern also sees the // and the line ends here, so one for several lines must have them")
	}

	return true
}

// deferred reports whether defer looks for what a rule here does: each of its checks is a rule of its own.
func (p *plan) deferred(it *item, args []any) bool {
	checks := map[string][]string{
		"no-defer-in-loop":         {"loop"},
		"no-deferred-call-chains":  {"callchain"},
		"no-exit-after-defer":      {"exitafterdefer"},
		"no-recover-outside-defer": {"recover", "immediaterecover"},
		"no-return-in-defer":       {"return"},
	}[it.rule]

	list, _ := argument(args, 0).([]any)
	given := flags(list)

	if len(args) == 0 || slices.Contains(given, "methodcall") {
		p.note(it.from, "its method-call check is not here: it only finds a deferred T.Method(v)")
	}

	return len(args) == 0 || slices.ContainsFunc(checks, func(check string) bool { return slices.Contains(given, check) })
}

// structTag sets the options that a config accepts in struct tags, and the keys that it leaves alone.
func (p *plan) structTag(it *item, args []any) {
	unchecked := []string{"protobuf", "required", "validate"}

	for _, arg := range args {
		key, options, _ := strings.Cut(strings.ReplaceAll(text(arg), " ", ""), ",")

		key, alone := strings.CutPrefix(key, "!")
		if slices.Contains(unchecked, key) {
			continue
		}

		if alone {
			it.set.Allow = append(it.set.Allow, key)
			continue
		}

		for option := range strings.FieldsFuncSeq(options, func(r rune) bool { return r == ',' }) {
			it.set.Allow = append(it.set.Allow, key+":"+option)
		}
	}

	p.note(it.from, "what protobuf, required and validate tags say is not checked here")
}

// packageNaming sets what a config of Revive says of the names of packages, which are for several rules here.
func packageNaming(it *item, options map[string]any) bool {
	is := func(option string) bool { return options[option] == true }

	switch it.rule {
	case "use-package-name-format":
		it.set.Pattern = text(options["conventionnamecheckregex"])
		return !is("skipconventionnamecheck")
	case "no-std-package-names":
		if is("checkcollisionwithallstd") {
			it.set.Kinds = []string{"common", "other"}
		}

		return !is("skipcollisionwithcommonstd")
	}

	more, _ := options["userdefinedbadnames"].([]any)
	it.set.Words = unlessEmpty(rules.Strings(more))

	allow := func(names ...string) {
		for _, name := range names {
			if !slices.ContainsFunc(it.set.Words, func(word string) bool { return strings.EqualFold(word, name) }) {
				it.set.Allow = append(it.set.Allow, name)
			}
		}
	}

	if !is("checkextrabadname") {
		allow("api", "helpers", "miscellaneous", "models", "shared", "utilities")
	}

	if is("skipdefaultbadnamecheck") {
		allow("common", "interfaces", "misc", "types", "util", "utils")
	}

	if is("skiptoplevelcheck") {
		allow("pkg")
	}

	return is("checkextrabadname") || !is("skipdefaultbadnamecheck") || !is("skiptoplevelcheck") || len(more) > 0
}

// startOfText matches the ^ that a pattern starts with, after its flags.
var startOfText = regexp.MustCompile(`^(\(\?\w+\))?\^`)

// documented sets the kinds of names that the rules about comments look at. The options of exported add
// some kinds or leave them out, and one is about another rule here.
func documented(it *item, args []any) bool {
	given := flags(args)

	if it.rule == "no-repeated-package-name" {
		return !slices.Contains(given, "disablestutteringcheck")
	}

	is := map[string]bool{
		"interface-methods":       slices.Contains(given, "checkpublicinterface"),
		"unexported-type-methods": slices.Contains(given, "checkprivatereceivers"),
	}
	for _, kind := range usualKinds {
		is[kind] = !slices.Contains(given, "disablecheckson"+kind)
	}

	it.set.Kinds = kinds(func(kind string) bool { return is[kind] })

	return it.set.Kinds == nil || len(it.set.Kinds) > 0
}

// varNaming sets what a config of Revive says of names: the initialisms that can be in any case, more of
// them, and a map.
func (p *plan) varNaming(it *item, args []any) bool {
	const third = 2 // the first two are lists

	list, _ := argument(args, third).([]any)
	options := optionsOf(list)
	is := func(option string) bool { return fmt.Sprint(options[option]) == "true" }

	if it.rule == "use-go-naming" {
		if is("uppercaseconst") {
			it.set.Allow = []any{"^_?[A-Z][A-Z0-9]*(_[A-Z0-9]+)*$"}
			p.note(it.from, "only constants can be in upper case there, and any name here")
		}

		return true
	}

	allow, _ := argument(args, 0).([]any)
	words, _ := argument(args, 1).([]any)
	it.set.Allow, it.set.Words = unlessEmpty(allow), unlessEmpty(rules.Strings(words))

	return !is("skipinitialismnamechecks")
}

// unlessEmpty returns nil for a list without anything, as two settings are the same with either.
func unlessEmpty[T any](list []T) []T {
	if len(list) == 0 {
		return nil
	}

	return list
}

// flags returns the options of a rule that are only names, without dashes and in lower case.
func flags(args []any) (all []string) {
	for _, arg := range args {
		all = append(all, strings.ToLower(strings.ReplaceAll(text(arg), "-", "")))
	}

	return all
}

// usualKinds are the kinds of names that the rules about comments look at, unless a config says so.
var usualKinds = []string{"types", "functions", "methods", "constants", "variables"}

// kinds returns those that has is true for, or nil when they are the usual ones.
func kinds(has func(kind string) bool) []string {
	all := []string{}

	for _, kind := range slices.Concat(usualKinds, []string{"interface-methods", "unexported-type-methods"}) {
		if has(kind) {
			all = append(all, kind)
		}
	}

	if slices.Equal(all, usualKinds) {
		return nil
	}

	return all
}

// functionLength sets the limit of the lines of a function or that of its statements, as the rule asks. It
// returns false without a limit.
func (p *plan) functionLength(it *item, lines, statements int) bool {
	if it.rule == "max-func-lines" {
		it.set.Max = limit(lines + endLines)
		return lines > 0
	}

	it.set.Max = limit(statements)

	if statements > 0 {
		p.note(it.from, "the statements of every function literal count here")
	}

	return statements > 0
}

// repeatedStrings sets what add-constant says of strings. Its numbers are texts too, and its lists have
// literals and patterns.
func (p *plan) repeatedStrings(it *item, options map[string]any) {
	most, err := strconv.Atoi(text(options["maxlitcount"]))
	if err != nil {
		most = reviveMaxStrings
	}

	it.set.Max, it.set.AllowIn = limit(most), split(text(options["ignorefuncs"]))

	for _, literal := range split(text(options["allowstrs"])) {
		if value, err := strconv.Unquote(literal); err == nil && value != "" { // that one is always fine here
			it.set.Allow = append(it.set.Allow, value)
		}
	}

	p.note(it.from, "strings of tests, logs and formats do not count here")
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

// split returns the parts of a text that has commas between them.
func split(text string) (parts []string) {
	for part := range strings.SplitSeq(text, ",") {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}

	return parts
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
func numbers(values ...any) []any {
	var all []float64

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

	var list []any
	for _, n := range slices.Compact(all) {
		list = append(list, n)
	}

	return list
}
