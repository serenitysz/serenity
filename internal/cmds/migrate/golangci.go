package migrate

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/naming"
)

// What golangci-lint does when a config does not say.
const (
	cyclopMaxComplexity   = 10
	funlenMaxLines        = 60
	funlenMaxStatements   = 40
	gocognitMaxComplexity = 30
	goconstMinOccurrences = 3
	goconstMinLength      = 3
	gocriticMaxResults    = 5
	gocycloMaxComplexity  = 30
	lllMaxLineLength      = 120
	nakedretMaxLines      = 30
	nestingBodyWidth      = 5
)

// golangciConfig is a config of golangci-lint, of version 1 or 2. upgrade moves what only version 1
// has to where version 2 has it.
type golangciConfig struct {
	Version any
	Run     struct {
		Tests              *bool
		SkipDirs           []string `json:"skip-dirs"`
		SkipFiles          []string `json:"skip-files"`
		SkipDirsUseDefault *bool    `json:"skip-dirs-use-default"`
		RelativePathMode   string   `json:"relative-path-mode"`
	}
	Linters struct {
		Default         string
		Enable, Disable []string
		EnableAll       bool `json:"enable-all"`
		DisableAll      bool `json:"disable-all"`
		Fast            bool
		Presets         []string
		Settings        golangciSettings
		Exclusions      struct {
			Generated   string
			Presets     []string
			Paths       []string
			PathsExcept []string `json:"paths-except"`
			Rules       []golangciExclusion
		}
	}
	LintersSettings golangciSettings `json:"linters-settings"`
	Formatters      struct{ Enable []string }
	Issues          struct {
		MaxPerLinter          *int `json:"max-issues-per-linter"`
		MaxSame               *int `json:"max-same-issues"`
		Exclude, Include      []string
		ExcludeUseDefault     *bool               `json:"exclude-use-default"`
		ExcludeRules          []golangciExclusion `json:"exclude-rules"`
		ExcludeDirs           []string            `json:"exclude-dirs"`
		ExcludeFiles          []string            `json:"exclude-files"`
		ExcludeDirsUseDefault *bool               `json:"exclude-dirs-use-default"`
		ExcludeGenerated      string              `json:"exclude-generated"`
	}
	Severity struct {
		Default         string
		DefaultSeverity string `json:"default-severity"`
		Rules           []golangciExclusion
	}

	dirs []string // the folders that version 1 leaves out
}

// golangciExclusion is a rule about the issues of some linters: it leaves them out, or gives them a
// severity.
type golangciExclusion struct {
	Linters            []string
	Path, Text, Source string
	PathExcept         string `json:"path-except"`
	Severity           string
}

type golangciSettings struct {
	Cyclop struct {
		MaxComplexity  int     `json:"max-complexity"`
		PackageAverage float64 `json:"package-average"`
		SkipTests      bool    `json:"skip-tests"` // in version 1
	}
	Forbidigo struct{ Forbid []any }
	Modernize struct{ Disable []string }
	Depguard  struct {
		Rules map[string]struct {
			Files, Allow []string
			Deny         []struct{ Pkg, Desc string }
		}
	}
	Funlen struct {
		Lines, Statements int
		IgnoreComments    *bool `json:"ignore-comments"`
	}
	Gocognit, Gocyclo struct {
		MinComplexity int `json:"min-complexity"`
	}
	Goconst struct {
		MinLen             int      `json:"min-len"`
		MinOccurrences     int      `json:"min-occurrences"`
		IgnoreCalls        *bool    `json:"ignore-calls"`
		ExcludeTypes       []string `json:"exclude-types"`
		IgnoreFunctions    []string `json:"ignore-functions"`
		IgnoreStrings      string   `json:"ignore-strings"` // in version 1
		IgnoreStringValues []string `json:"ignore-string-values"`
	}
	Gocritic struct {
		EnableAll      bool     `json:"enable-all"`
		DisableAll     bool     `json:"disable-all"`
		EnabledChecks  []string `json:"enabled-checks"`
		DisabledChecks []string `json:"disabled-checks"`
		EnabledTags    []string `json:"enabled-tags"`
		DisabledTags   []string `json:"disabled-tags"`
		Settings       map[string]any
	}
	Goheader struct {
		Values       struct{ Const, Regexp map[string]string }
		Template     string
		TemplatePath string `json:"template-path"`
	}
	Gomodguard struct {
		Allowed struct{ Modules, Domains []string }
		Blocked struct {
			Modules  []map[string]golangciModule
			Versions []any
		}
	}
	GomodguardV2 struct {
		Allowed []any
		Blocked []golangciModule
	} `json:"gomodguard_v2"`
	Lll struct {
		LineLength int `json:"line-length"`
		TabWidth   int `json:"tab-width"`
	}
	Mnd, Gomnd struct {
		Checks           []string
		IgnoredNumbers   []any    `json:"ignored-numbers"`
		IgnoredFiles     []string `json:"ignored-files"`
		IgnoredFunctions []string `json:"ignored-functions"`
	}
	Nakedret struct {
		MaxFuncLines *int `json:"max-func-lines"`
	}
	Govet struct {
		Enable, Disable []string
		DisableAll      bool `json:"disable-all"`
	}
	Predeclared struct {
		Ignore     any  // a string with commas in version 1, and a list in version 2
		Q          bool // in version 1
		Everywhere bool `json:"qualified-name"`
	}
	Revive                            map[string]any
	Staticcheck, Stylecheck, Gosimple struct {
		Checks, Initialisms []string
		DotImportWhitelist  []string `json:"dot-import-whitelist"`
	}
}

// golangciModule is a module that gomodguard blocks. MatchType and Version are only in its version 2.
type golangciModule struct {
	Module, Version, Reason string
	MatchType               string `json:"match-type"`
	Recommendations         []string
}

// isV2 reports whether the config is of version 2 of golangci-lint.
func (c *golangciConfig) isV2() bool { return fmt.Sprint(c.Version) == "2" }

// base returns the folder that the paths of the exclusions are relative to. path is the config, and
// root the folder of the new one, which stands for the one that golangci-lint runs in.
func (c *golangciConfig) base(path, root string) string {
	switch mode := c.Run.RelativePathMode; {
	case mode == "gomod":
		return up(root, "go.mod")
	case mode == "gitroot":
		return up(root, ".git")
	case path != "" && (mode == "cfg" || mode == "" && c.isV2()):
		return filepath.Dir(path)
	default:
		return root
	}
}

// upgrade gives a config the form of version 2, and the linters their names of today.
func (c *golangciConfig) upgrade() {
	l := &c.Linters
	names := map[string]string{"gomnd": "mnd"}

	if c.isV2() {
		names["stylecheck"], names["gosimple"] = "staticcheck", "staticcheck"
	} else {
		switch {
		case l.EnableAll:
			l.Default = "all"
		case l.DisableAll:
			l.Default = "none"
		}

		l.Settings = c.LintersSettings
		if len(l.Settings.Mnd.Checks)+len(l.Settings.Mnd.IgnoredNumbers)+len(l.Settings.Mnd.IgnoredFunctions) == 0 {
			l.Settings.Mnd = l.Settings.Gomnd
		}

		l.Exclusions.Generated = c.Issues.ExcludeGenerated
		l.Exclusions.Rules = c.Issues.ExcludeRules
		l.Exclusions.Paths = slices.Concat(c.Run.SkipFiles, c.Issues.ExcludeFiles)

		for _, text := range c.Issues.Exclude {
			l.Exclusions.Rules = append(l.Exclusions.Rules, golangciExclusion{Text: text})
		}

		if by := c.Issues.ExcludeUseDefault; by == nil || *by {
			for _, about := range aboutComments {
				if !slices.Contains(c.Issues.Include, about.id) {
					l.Exclusions.Rules = append(l.Exclusions.Rules, about.golangciExclusion)
				}
			}
		}

		c.dirs = slices.Concat(c.Run.SkipDirs, c.Issues.ExcludeDirs)
		c.Severity.Default = cmp.Or(c.Severity.Default, c.Severity.DefaultSeverity)
	}

	lists := []*[]string{&l.Enable, &l.Disable}
	for i := range l.Exclusions.Rules {
		lists = append(lists, &l.Exclusions.Rules[i].Linters)
	}

	for i := range c.Severity.Rules {
		lists = append(lists, &c.Severity.Rules[i].Linters)
	}

	for _, list := range lists {
		for i, name := range *list {
			(*list)[i] = cmp.Or(names[name], name)
		}
	}
}

// aboutComments are the exclusions of missing comments, by their ids. Version 1 of golangci-lint has them
// unless a config says no, and version 2 has a preset with all of them.
var aboutComments = [...]struct {
	id string
	golangciExclusion
}{
	{"EXC0011", golangciExclusion{
		Linters: []string{"staticcheck", "stylecheck"}, Text: "(ST1000|ST1020|ST1021|ST1022)",
	}},
	{"EXC0012", golangciExclusion{
		Linters: []string{revive},
		Text:    `exported (.+) should have comment( \(or a comment on this block\))? or be unexported`,
	}},
	{"EXC0013", golangciExclusion{
		Linters: []string{revive}, Text: `package comment should be of the form "(.+)..."`,
	}},
	{"EXC0014", golangciExclusion{
		Linters: []string{revive}, Text: `comment on exported (.+) should be of the form "(.+)..."`,
	}},
	{"EXC0015", golangciExclusion{Linters: []string{revive}, Text: "should have a package comment"}},
}

// fastLinters are those with an equivalent here that need no types, which golangci-lint can run alone.
var fastLinters = []string{
	"cyclop", "depguard", "funlen", "gocognit", "gocyclo", "goheader", "gomodguard", "gomodguard_v2", "lll", "mnd",
	"nakedret", "nestif",
}

// onceFast are the linters that need types since version 2.
var onceFast = []string{"goconst", "predeclared"}

// state is whether a config turns something on, and whether it turns it off by its name.
type state struct{ on, off bool }

func (c *golangciConfig) has(linter string) state {
	l := &c.Linters
	on, fast := false, slices.Contains(fastLinters, linter) || slices.Contains(onceFast, linter) && !c.isV2()

	switch {
	case slices.Contains(l.Disable, linter):
		return state{off: true}
	case slices.Contains(l.Enable, linter), l.Default == "all":
		on = true
	case l.Default == "fast":
		on = fast
	case l.Default != "none":
		on = linter == "staticcheck" || linter == "govet" || linter == "gosimple" && !c.isV2()
	}

	return state{on: on && (fast || !l.Fast)}
}

// severity returns what the config makes of the issues of a linter, or "" when it does not say.
func (c *golangciConfig) severity(linter string) string {
	name := c.Severity.Default

	for _, rule := range c.Severity.Rules {
		if slices.Contains(rule.Linters, linter) && rule.Path == "" && rule.Text == "" && rule.Source == "" {
			name = rule.Severity
		}
	}

	return strings.TrimPrefix(name, "@linter")
}

// item returns a linter, or one of its checks, with the severity of the linter.
func (c *golangciConfig) item(linter, from string) item {
	return newItem(from, severityOf(c.severity(linter)))
}

// golangciFile adds what the config of golangci-lint at path has. root is the folder of the new one.
func (p *plan) golangciFile(tree map[string]any, path, root string) error {
	c := &golangciConfig{}

	if err := p.decode(tree, c); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: the caller names the file
	}

	c.upgrade()

	p.project = newProject(root, c.base(path, root))
	l := &c.Linters
	p.others = l.Default == "all" || l.Default == "fast"

	p.golangciLinters(c)
	p.golangciChecks(c)
	p.gocritic(c)

	if c.has(revive).on {
		p.golangciRevive(c)
	}

	if len(l.Presets) > 0 {
		p.note("presets", "the linters of %s are not looked at: enable them by name", strings.Join(l.Presets, ", "))
	}

	if !p.others {
		p.keep(c)
	}

	p.golangciExclusions(c)

	if c.Issues.MaxPerLinter != nil && c.Issues.MaxSame != nil && *c.Issues.MaxPerLinter == 0 && *c.Issues.MaxSame == 0 {
		p.issues.Max = new(uint16)
	}

	// There, an issue of any severity makes a run fail.
	if slices.ContainsFunc(p.items, func(it item) bool { return it.set.Severity == "info" }) {
		p.issues.FailOn = "info"
	}

	return nil
}

// keep adds the linters that are on by their names and that nothing here replaces as a whole.
func (p *plan) keep(c *golangciConfig) {
	names := slices.Concat([]string{"errcheck", "govet", "ineffassign", "staticcheck", "unused"}, c.Linters.Enable)
	if c.Linters.Default == "none" {
		names = c.Linters.Enable
	}

	for _, name := range slices.Concat(names, c.Formatters.Enable) {
		same, similar := rules.Replacing(name)
		if len(same)+len(similar) == 0 && name != revive && !slices.Contains(c.Linters.Disable, name) {
			p.unmatched = append(p.unmatched, name)
		}
	}
}

// look adds a linter or a check that is on. set gets its settings, and returns false when they leave
// nothing that a rule here does.
func (p *plan) look(is state, it item, set func(it *item) bool) {
	switch {
	case is.on:
		p.add(it, set)
	case is.off:
		p.turnOff(it.from)
	}
}

// golangciLinters adds the linters that have one equivalent here.
func (p *plan) golangciLinters(c *golangciConfig) {
	s := &c.Linters.Settings
	look := func(name string, set func(it *item) bool) { p.look(c.has(name), c.item(name, name), set) }

	p.golangciLimits(c, look)
	look("lll", func(it *item) bool {
		if s.Lll.TabWidth > 1 {
			p.note(it.from, "a tab counts as %d characters there, and as 1 here", s.Lll.TabWidth)
		}

		it.set.Max = limit(cmp.Or(s.Lll.LineLength, lllMaxLineLength))

		return true
	})
	look("nakedret", func(it *item) bool {
		lines := s.Nakedret.MaxFuncLines
		if lines == nil {
			lines = new(nakedretMaxLines)
		}

		// It does not count the last line, and with 0 no function can have bare returns.
		if *lines > 0 {
			it.set.Max = limit(*lines + 1)
		}

		return true
	})
	look("mnd", func(it *item) bool { return p.magicNumbers(it, s) })
	look("forcetypeassert", asItIs)
	look("wrapcheck", asItIs)
	look("perfsprint", asItIs)
	look("forbidigo", func(*item) bool { return len(s.Forbidigo.Forbid) == 0 }) // print is in its own list of names
	look("prealloc", asItIs)
	look("unparam", asItIs)
	look("errname", func(it *item) bool {
		p.note(it.from, "it also looks at the names of error types")
		return true
	})
	look("predeclared", func(it *item) bool { return p.builtins(it, s) })
	p.goheader(c)

	if c.has("depguard").on {
		p.depguard(c)
	}

	if c.has("gomodguard").on {
		p.gomodguard(c)
	}

	if c.has("gomodguard_v2").on {
		p.gomodguardV2(c)
	}
}

// golangciLimits adds the linters that ask for small and simple functions, and goconst.
func (p *plan) golangciLimits(c *golangciConfig, look func(name string, set func(it *item) bool)) {
	s := &c.Linters.Settings

	look("funlen", func(it *item) bool {
		if !p.functionLength(it, cmp.Or(s.Funlen.Lines, funlenMaxLines), cmp.Or(s.Funlen.Statements, funlenMaxStatements)) {
			return false
		}

		ignored := s.Funlen.IgnoreComments
		if it.rule == "max-func-lines" && (ignored != nil && *ignored || ignored == nil && c.isV2()) {
			p.note(it.from, "comments do not count there, and count here")
		}

		return true
	})
	look("gocognit", func(it *item) bool {
		it.set.Max = limit(cmp.Or(s.Gocognit.MinComplexity, gocognitMaxComplexity))
		return true
	})
	look("gocyclo", func(it *item) bool {
		it.set.Max = limit(cmp.Or(s.Gocyclo.MinComplexity, gocycloMaxComplexity))
		return true
	})
	look("cyclop", func(it *item) bool {
		it.set.Max = limit(cmp.Or(s.Cyclop.MaxComplexity, cyclopMaxComplexity))

		if s.Cyclop.SkipTests {
			it.except = []*filter{testFiles}
		}

		if s.Cyclop.PackageAverage > 0 {
			p.note(it.from, "its package-average has no equivalent")
		}

		p.note(it.from, countsDefault)

		return true
	})
	look("goconst", func(it *item) bool { return p.repeats(it, s) })
	look("nestif", asItIs) // its limit is not one of levels
}

// asItIs is for what has no settings that matter here.
func asItIs(*item) bool { return true }

func (p *plan) builtins(it *item, s *golangciSettings) bool {
	it.set.Allow, _ = s.Predeclared.Ignore.([]any)

	for name := range strings.SplitSeq(text(s.Predeclared.Ignore), ",") {
		if name = strings.TrimSpace(name); name != "" {
			it.set.Allow = append(it.set.Allow, name)
		}
	}

	if s.Predeclared.Q || s.Predeclared.Everywhere {
		p.note(it.from, "it also looks at methods and fields")
	}

	return true
}

// repeats sets what goconst says of strings. Unless a config asks for those in calls, it does not count them.
func (p *plan) repeats(it *item, s *golangciSettings) bool {
	g := &s.Goconst
	it.set.Max = limit(cmp.Or(g.MinOccurrences, goconstMinOccurrences) - 1)

	excluded := strings.ToLower(strings.Join(g.ExcludeTypes, ","))
	if excluded == "" && (g.IgnoreCalls == nil || *g.IgnoreCalls) || slices.Contains(split(excluded), "call") {
		it.set.AllowIn = []string{"."}
	} else {
		for _, name := range g.IgnoreFunctions {
			it.set.AllowIn = append(it.set.AllowIn, "^"+regexp.QuoteMeta(name)+"$")
		}
	}

	if g.MinLen > goconstMinLength || g.IgnoreStrings != "" || len(g.IgnoreStringValues) > 0 {
		p.note(it.from, "its min-len and its patterns of strings have no equivalent")
	}

	return true
}

// goheader adds the linter with that name, which does nothing without a template.
func (p *plan) goheader(c *golangciConfig) {
	const name = "goheader"

	h := &c.Linters.Settings.Goheader
	if h.Template == "" && h.TemplatePath == "" {
		return
	}

	p.look(c.has(name), c.item(name, name), func(it *item) bool {
		if h.Template == "" {
			p.note(name, "its template is in a file: write it as the pattern of %s", it.rule)
			return false
		}

		it.set.Pattern = p.headerPattern(name, &c.Linters.Settings)

		return true
	})
}

// valueOfHeader matches a value in a template of goheader, such as {{ YEAR }}, also after regexp.QuoteMeta.
var valueOfHeader = regexp.MustCompile(`\\?\{\\?\{\s*([\w-]+)\s*\\?\}\\?\}`)

// headerPattern returns the pattern for a template of goheader, which is the text of a header without the marks
// of a comment.
func (p *plan) headerPattern(from string, s *golangciSettings) string {
	const year, years = `\d{4}`, `(\d{4}-)?\d{4}`

	values := map[string]string{"year": year, "mod-year": year, "year-range": years, "mod-year-range": years}
	for name, value := range s.Goheader.Values.Regexp {
		values[strings.ToLower(name)] = "(" + value + ")"
	}

	for name, value := range s.Goheader.Values.Const {
		values[strings.ToLower(name)] = regexp.QuoteMeta(value)
	}

	text := regexp.QuoteMeta(strings.TrimSpace(s.Goheader.Template))
	pattern := `^(//|/\*)? ?` + strings.ReplaceAll(text, "\n", `\n(// ?)?`)

	for range values { // a value can have others
		pattern = valueOfHeader.ReplaceAllStringFunc(pattern, func(name string) string {
			value := values[strings.ToLower(valueOfHeader.FindStringSubmatch(name)[1])]
			if value == year || value == years {
				p.note(from, "any year is fine here, and not only the current one")
			}

			return cmp.Or(value, name)
		})
	}

	return pattern
}

func (p *plan) magicNumbers(it *item, s *golangciSettings) bool {
	it.except = []*filter{testFiles}

	for _, file := range s.Mnd.IgnoredFiles {
		f := p.filter(file, file)
		f.absolute = true
		it.except = append(it.except, f)
	}

	it.set.Allow = numbers(s.Mnd.IgnoredNumbers...)

	if len(s.Mnd.IgnoredFunctions) > 0 {
		p.note(it.from, "the numbers in the calls of its ignored-functions count here")
	}

	p.note(it.from, "it only looks at numbers in some places, and this rule anywhere")

	return true
}

// depguard adds each of its lists, which can be for some files only.
func (p *plan) depguard(c *golangciConfig) {
	const name = "depguard"

	lists := c.Linters.Settings.Depguard.Rules
	found := false

	for _, key := range slices.Sorted(maps.Keys(lists)) {
		list := lists[key]

		var only, except []*filter

		for _, file := range list.Files {
			file, not := strings.CutPrefix(file, "!")
			file = strings.NewReplacer("${base-path}", "", "${config-path}", "").Replace(file)

			f := testFiles
			if file != "$test" {
				f = p.filter(file, globExpr(file))
				f.absolute = true
			}

			if not {
				except = append(except, f)
			} else {
				only = append(only, f)
			}
		}

		if slices.Contains(list.Files, "$all") {
			only = nil
		}

		if len(list.Allow) > 0 {
			p.note(name, "what the list %s allows has no equivalent", key)
		}

		blocked := rules.Imports{}

		for _, deny := range list.Deny {
			path, exact := strings.CutSuffix(deny.Pkg, "$")
			if path = strings.TrimSuffix(path, "/"); !exact {
				path += rules.Below
			}

			p.blockPath(name, blocked, path, deny.Desc)
		}

		if len(blocked) > 0 {
			found = true
			it := c.item(name, name)
			it.only, it.except = only, except
			p.block(it, blocked)
		}
	}

	if !found {
		p.unmatched = append(p.unmatched, name)
	}
}

func (p *plan) gomodguard(c *golangciConfig) {
	const name = "gomodguard"

	s := &c.Linters.Settings.Gomodguard
	blocked := rules.Imports{}

	for _, modules := range s.Blocked.Modules {
		for path, module := range modules {
			p.blockPath(name, blocked, path+rules.Below, module.advice())
		}
	}

	if len(s.Allowed.Modules)+len(s.Allowed.Domains) > 0 {
		p.note(name, "what it allows has no equivalent")
	}

	if len(s.Blocked.Versions) > 0 {
		p.note(name, "its versions have no equivalent")
	}

	p.block(c.item(name, name), blocked)
}

func (p *plan) gomodguardV2(c *golangciConfig) {
	const name = "gomodguard_v2"

	s := &c.Linters.Settings.GomodguardV2
	blocked := rules.Imports{}

	for _, module := range s.Blocked {
		switch {
		case module.Version != "":
			p.note(name, "%s cannot be blocked by its version here", module.Module)
		case module.MatchType == "regex":
			p.note(name, "%s cannot be blocked here", module.Module)
		default:
			p.blockPath(name, blocked, module.Module+rules.Below, module.advice())
		}
	}

	if len(s.Allowed) > 0 {
		p.note(name, "what it allows has no equivalent")
	}

	p.block(c.item(name, name), blocked)
}

// advice returns what to say about an import of a module.
func (m golangciModule) advice() string {
	message := ""
	if len(m.Recommendations) > 0 {
		message = "use " + strings.Join(m.Recommendations, " or ")
	}

	if message != "" && m.Reason != "" {
		message += ": "
	}

	return message + m.Reason
}

// golangciChecks adds the checks of staticcheck, govet and modernize that have an equivalent. In version 1 of
// golangci-lint, stylecheck and gosimple have some of those of staticcheck.
func (p *plan) golangciChecks(c *golangciConfig) {
	s := &c.Linters.Settings

	for _, id := range equivalents("staticcheck ") {
		linter, set := "staticcheck", &s.Staticcheck

		if category := strings.TrimRight(id, "0123456789"); !c.isV2() {
			switch category {
			case "ST":
				linter, set = "stylecheck", &s.Stylecheck
			case "S":
				linter, set = "gosimple", &s.Gosimple
			case "QF":
				continue // it came with version 2
			}
		}

		check := stateOf(set.Checks, id)
		if len(set.Checks) == 0 { // version 1 has all of them on
			check.on = !c.isV2() || !slices.Contains([]string{"ST1000", "ST1003", "ST1016", "ST1020", "ST1021", "ST1022"}, id)
		}

		p.look(c.has(linter).and(check), c.item(linter, linter+" "+id), func(it *item) bool {
			p.staticcheck(it, id, set.Initialisms)

			if id == "ST1001" && len(set.DotImportWhitelist) > 0 {
				p.note(it.from, "its dot-import-whitelist is not allowed here")
			}

			return true
		})
	}

	v := &s.Govet
	for _, name := range equivalents("govet ") {
		on, off := slices.Contains(v.Enable, name), slices.Contains(v.Disable, name)
		p.look(c.has("govet").and(state{on || !off && !v.DisableAll, off && !on}), c.item("govet", "govet "+name), asItIs)
	}

	for _, name := range equivalents("modernize ") {
		off := slices.Contains(s.Modernize.Disable, name)
		p.look(c.has("modernize").and(state{!off, off}), c.item("modernize", "modernize "+name), asItIs)
	}
}

// gocritic adds the checks of gocritic that have an equivalent. The tags of a check say whether it is on
// without a setting.
func (p *plan) gocritic(c *golangciConfig) {
	g := &c.Linters.Settings.Gocritic
	tags := map[string][]string{
		"builtinShadow":         {"style", "opinionated"},
		"builtinShadowDecl":     {"diagnostic", "experimental"},
		"captLocal":             {"style"},
		"commentFormatting":     {"style"},
		"defaultCaseOrder":      {"style"},
		"deferInLoop":           {"diagnostic", "experimental"},
		"dupBranchBody":         {"diagnostic"},
		"dupCase":               {"diagnostic"},
		"dupSubExpr":            {"diagnostic"},
		"exitAfterDefer":        {"diagnostic"},
		"importShadow":          {"style", "opinionated"},
		"nestingReduce":         {"style", "opinionated", "experimental"},
		"singleCaseSwitch":      {"style"},
		"tooManyResultsChecker": {"style", "opinionated", "experimental"},
		"unnamedResult":         {"style", "opinionated", "experimental"},
	}

	for _, name := range equivalents("gocritic ") {
		tagged := func(list []string) bool {
			return slices.ContainsFunc(tags[name], func(tag string) bool { return slices.Contains(list, tag) })
		}
		off := tagged(g.DisabledTags) || slices.Contains(g.DisabledChecks, name)
		usual := !g.DisableAll && !tagged([]string{"experimental", "opinionated", "performance", "security"})
		on := usual || g.EnableAll || tagged(g.EnabledTags) || slices.Contains(g.EnabledChecks, name)

		p.look(c.has("gocritic").and(state{on && !off, off}), c.item("gocritic", "gocritic "+name), func(it *item) bool {
			settings := optionsOf([]any{optionsOf([]any{g.Settings})[strings.ToLower(name)]})

			switch name {
			case "captLocal":
				p.note(it.from, "it looks at variables too here")
			case "commentFormatting":
				p.note(it.from, codeIsFine)
			case "nestingReduce": // it reports as many as the limit
				it.set.Max = limit(whole(settings["bodywidth"], nestingBodyWidth) - 1)
			case "tooManyResultsChecker":
				it.set.Max = limit(whole(settings["maxresults"], gocriticMaxResults))
			}

			return true
		})
	}
}

// staticcheck sets what a rule here has to be told to find the same as a check of staticcheck, which can
// have a list of initialisms of its own.
func (p *plan) staticcheck(it *item, id string, words []string) {
	const usual = `ACL API ASCII CPU CSS DNS EOF GUID HTML HTTP HTTPS ID IP JSON QPS RAM RPC SLA SMTP SQL SSH TCP TLS
		TTL UDP UI GID UID UUID URI URL UTF8 VM XML XMPP XSRF XSS SIP RTP AMQP DB TS`

	of := func(some ...string) []string {
		return kinds(func(kind string) bool { return slices.Contains(some, kind) })
	}

	switch id {
	case "S1002", "ST1001":
		it.except = []*filter{testFiles}
	case "ST1020":
		it.set.Kinds = of("functions", "methods")
	case "ST1021":
		it.set.Kinds = of("types")
	case "ST1022":
		it.set.Kinds = of("constants", "variables")
	case "ST1003":
		if it.rule != "use-initialisms" {
			return
		}

		if words == nil {
			words = strings.Fields(usual)
		}

		for _, word := range words {
			if !naming.IsInitialism(word) {
				it.set.Words = append(it.set.Words, word)
			}
		}

		for _, word := range append(strings.Fields(usual), "IDS", "LHS", "RHS") {
			if naming.IsInitialism(word) && !slices.Contains(words, word) {
				it.set.Allow = append(it.set.Allow, word)
			}
		}
	}
}

// and returns the state of a check of the linter that s is about.
func (s state) and(check state) state { return state{s.on && check.on, s.on && check.off} }

// stateOf returns what a list of staticcheck says of a check. The last one that is about the check
// counts, and - turns it off.
func stateOf(list []string, id string) (is state) {
	category := strings.TrimRight(id, "0123456789")

	for _, check := range list {
		check, not := strings.CutPrefix(check, "-")
		start, all := strings.CutSuffix(check, "*")

		// S* is about S1002, and not about ST1005.
		if check == "all" || strings.EqualFold(check, id) || all && (start == "" || start == category ||
			strings.HasPrefix(id, start) && len(start) > len(category)) {
			is = state{!not, not}
		}
	}

	return is
}

func (p *plan) golangciRevive(c *golangciConfig) {
	settings := c.Linters.Settings.Revive
	cfg := reviveConfig{EnableDefaultRules: len(settings) == 0} // with any setting, only the rules named are on

	_ = p.decode(withoutDashes(settings), &cfg)

	if severity := c.severity(revive); severity != "" {
		cfg.Severity = severity
		for i := range cfg.Rules {
			cfg.Rules[i].Severity = ""
		}
	}

	p.inside = true
	p.revive(&cfg, "error")
}

// golangciExclusions adds what the config leaves out: files, and the issues of some linters.
func (p *plan) golangciExclusions(c *golangciConfig) {
	ex := &c.Linters.Exclusions

	if c.Run.Tests != nil && !*c.Run.Tests {
		p.exclude = append(p.exclude, testFiles)
	}

	for _, path := range ex.Paths {
		p.exclude = append(p.exclude, p.filter(path, path))
	}

	for _, dir := range c.dirs {
		f := p.filter(dir, dir)
		f.folder = true
		p.exclude = append(p.exclude, f)
	}

	isOn := func(set *bool) bool { return set == nil || *set }
	if !c.isV2() && isOn(c.Issues.ExcludeDirsUseDefault) && isOn(c.Run.SkipDirsUseDefault) {
		for _, name := range []string{"third_party", "examples", "Godeps", "builtin"} {
			f := p.filter("", "(^|/)"+name+"($|/)")
			f.folder = true
			p.exclude = append(p.exclude, f)
		}
	}

	if len(ex.PathsExcept) > 0 {
		p.note("paths-except", "there is no list of the only files to check here")
	}

	if ex.Generated == "disable" {
		p.files.Generated = rules.GeneratedLint
	}

	if slices.Contains(ex.Presets, "comments") {
		for _, about := range aboutComments {
			ex.Rules = append(ex.Rules, about.golangciExclusion)
		}
	}

	for i := range ex.Rules {
		p.leaveOut(&ex.Rules[i])
	}
}

// leaveOut takes the files of a rule out of the items of its linters. Nothing here is about the text of
// an issue or of the code, but a text can stand for all that a check says.
func (p *plan) leaveOut(rule *golangciExclusion) {
	var kept []item

	left := map[string]bool{} // what the rule leaves out in part

	for _, it := range p.items {
		left[it.from] = left[it.from] || it.saysAll(rule.Text)
	}

	for _, it := range p.items {
		linter, check, _ := strings.Cut(it.from, " ")
		named, all := slices.Contains(rule.Linters, linter), it.saysAll(rule.Text)

		switch {
		case !named && len(rule.Linters) > 0, !all && left[it.from]:
		case all && rule.Source == "" && rule.PathExcept == "":
			if rule.Path == "" {
				p.off[it.rule] = true
				continue
			}

			it.except = append(slices.Clip(it.except), p.filter(rule.Path, rule.Path))
		case all && rule.Text == "":
			by, expr := "source", rule.Source
			if expr == "" {
				by, expr = "path-except", rule.PathExcept
			}

			p.note(linter, "its exclusion by %s has no equivalent: %s", by, expr)
		case all, named && check == "", check != "" && strings.Contains(rule.Text, check):
			p.note(it.from, "its exclusion by text has no equivalent: %s", rule.Text)
		}

		kept = append(kept, it)
	}

	p.items = kept
}

// saysAll reports whether an expression matches all that a check of a linter says of what a rule here is
// about. That starts with the name of the check, and some always say the same.
func (it *item) saysAll(expr string) bool {
	text, err := regexp.Compile(expr)
	if err != nil {
		return false
	}

	_, check, _ := strings.Cut(it.from, " ")

	says := map[string]string{
		"no-empty-blocks":          "this block is empty, you can remove it",
		"no-repeated-package-name": "type name will be used as a.AB by other packages, and that stutters",
		"use-comment-spacing":      "no space between comment delimiter and comment text",
		"use-doc-comment-format":   `comment on exported function F should be of the form "F ..."`,
		"use-exported-comments":    "exported function F should have comment or be unexported",
		"use-file-header":          "the file doesn't have an appropriate header",
		"use-package-comments":     "should have a package comment",
	}[it.rule]

	return expr == "" ||
		check != "" && (text.MatchString(check+": ") || says != "" && text.MatchString(check+": "+says))
}
