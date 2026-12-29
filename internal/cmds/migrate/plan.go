package migrate

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/rules"
)

// plan is what the config of another linter comes to here.
type plan struct {
	project *project
	similar bool // rules that are only similar count too
	inside  bool // Revive runs in golangci-lint, where it sees the whole path of a file

	items []item
	// off has the rules here whose equivalent there is turned off by its name.
	off     map[string]bool
	notes   []note
	exclude []*filter // files that nothing is checked in

	// alike has the rules there that only have a similar one here, and unmatched those without any.
	// others is set when that also goes for all those that the linter has and the config does not name.
	alike, unmatched []string
	others           bool
	unused           []string // the exclusions there that no file matches

	files  rules.FilesConfig
	issues issues
}

// issues has the settings for the issues that a migrated config can have.
type issues struct {
	Max    *uint16 `json:"max,omitempty"`
	FailOn string  `json:"failOn,omitempty"`
}

// note is something that is not the same here.
type note struct {
	About string `json:"about"`
	Text  string `json:"text"`
}

// item is a rule of the other linter that is on, with its equivalent here.
type item struct {
	from string // such as "revive argument-limit" or "funlen"
	rule string
	set  rules.RuleConfig
	// only and except are the files that it is for. It is for all without them.
	only, except []*filter
}

// note adds what is not the same here, once.
func (p *plan) note(about, format string, args ...any) {
	if n := (note{about, fmt.Sprintf(format, args...)}); !slices.Contains(p.notes, n) {
		p.notes = append(p.notes, n)
	}
}

// filter returns the files that a regular expression matches, for something that the config has as text.
func (p *plan) filter(text, expr string) *filter {
	re, err := regexp.Compile(expr)
	if err != nil {
		p.note("exclusions", "%s is not a valid pattern", text)

		re = regexp.MustCompile(`$^`) // of a file with no name
	}

	return &filter{text: text, re: re}
}

// testFiles are the files that go test adds to a package.
var testFiles = &filter{globs: []string{"*_test.go"}}

// newItem returns a rule there that is on.
func newItem(from, severity string) item {
	return item{from: from, set: rules.RuleConfig{Severity: severity}}
}

// add adds a rule there that is on, by the rules here that do what it does. set gets the settings of each
// one, and returns false when they leave nothing that it does.
func (p *plan) add(it item, set func(it *item) bool) {
	found, similar := replacing(it.from)

	switch {
	case p.similar:
		found = append(found, similar...)
	case len(found) == 0 && len(similar) > 0:
		p.alike = append(p.alike, it.from)
		return
	}

	added := false

	for _, rule := range found {
		one := it
		one.rule = rule.Name

		if set(&one) {
			p.items = append(p.items, one)
			added = true
		}
	}

	if !added {
		p.unmatched = append(p.unmatched, it.from)
	}
}

// block adds the packages that a list there blocks.
func (p *plan) block(it item, packages rules.Imports) {
	it.set.Packages = packages
	p.add(it, func(*item) bool { return len(packages) > 0 })
}

// has reports whether a check of staticcheck was added.
func (p *plan) has(id string) bool {
	return slices.ContainsFunc(p.items, func(it item) bool { return strings.HasSuffix(it.from, " "+id) })
}

// turnOff takes note of a rule there that the config turns off by its name.
func (p *plan) turnOff(from string) {
	same, similar := replacing(from)
	for _, rule := range append(same, similar...) {
		p.off[rule.Name] = true
	}
}

// replacing returns the rules here for one there. The check alone names it, as version 1 of
// golangci-lint has those of staticcheck in gosimple and stylecheck.
func replacing(from string) (same, similar []*rules.RuleMetadata) {
	return rules.Replacing(from[strings.LastIndexByte(from, ' ')+1:])
}

// severityOf returns the first of the severities that is one, by the names that linters give them.
func severityOf(names ...string) string {
	switch name := strings.ToLower(cmp.Or(names...)); name {
	case "warning", "warn", "medium", "minor":
		return "warn"
	case "info", "information", "note", "notice", "hint", "low":
		return "info"
	default:
		return "error"
	}
}

// limit returns a number as the limit of a rule.
func limit(n int) *uint16 { return new(uint16(min(max(n, 1), math.MaxUint16))) }

// strictest returns the settings that report all that a or b does.
func strictest(a, b rules.RuleConfig) rules.RuleConfig {
	order := []string{"", "info", "warn", "error"}
	if slices.Index(order, b.Severity) > slices.Index(order, a.Severity) {
		a.Severity = b.Severity
	}

	if a.Max != nil && (b.Max == nil || *b.Max < *a.Max) { // without a limit, no-bare-returns allows none
		a.Max = b.Max
	}

	if a.Min == nil || b.Min != nil && *b.Min > *a.Min {
		a.Min = b.Min
	}

	a.Pattern = cmp.Or(a.Pattern, b.Pattern)

	if a.TabWidth == nil || b.TabWidth != nil && *b.TabWidth > *a.TabWidth { // without one, it is 1
		a.TabWidth = b.TabWidth
	}

	if a.Packages != nil {
		a.Packages, a.Allow = strictestImports(&a, &b)
	} else {
		a.Allow = both(a.Allow, b.Allow)
	}

	a.AllowIn, a.Skip = both(a.AllowIn, b.AllowIn), both(a.Skip, b.Skip)
	a.Words, a.Characters = either(a.Words, b.Words), either(a.Characters, b.Characters)
	a.Functions, a.Deny = either(a.Functions, b.Functions), either(a.Deny, b.Deny)

	for _, pattern := range b.Patterns {
		if !slices.Contains(a.Patterns, pattern) {
			a.Patterns = append(slices.Clip(a.Patterns), pattern)
		}
	}

	ofA, ofB := a.Kinds, b.Kinds
	a.Kinds = kinds(func(kind string) bool {
		return has(ofA, kind) || has(ofB, kind)
	})

	if b.KeepScope == nil {
		a.KeepScope = nil
	}

	return a
}

// both returns what is in two lists.
func both[T comparable](a, b []T) (all []T) {
	for _, value := range a {
		if slices.Contains(b, value) {
			all = append(all, value)
		}
	}

	return all
}

// either returns what is in one of two lists, in order.
func either(a, b []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(slices.Concat(a, b))))
}

// strictestImports returns what a or b blocks, and what one of them allows and the other one does not block.
func strictestImports(a, b *rules.RuleConfig) (blocked rules.Imports, allow []any) {
	blocked = maps.Clone(b.Packages)
	for path, message := range a.Packages {
		blocked[path] = cmp.Or(message, blocked[path])
	}

	for _, path := range slices.Concat(a.Allow, b.Allow) {
		if one := anyOf(text(path)); !blocks(a, one) && !blocks(b, one) && !slices.Contains(allow, path) {
			allow = append(allow, path)
		}
	}

	return blocked, allow
}

// anyOf returns the path of a package that a pattern has, and that no longer pattern would have.
func anyOf(pattern string) string { return strings.ReplaceAll(pattern, rules.AnyImport, "?") }

// blocks reports whether some settings block the package at a path.
func blocks(set *rules.RuleConfig, path string) bool {
	patterns := slices.AppendSeq(rules.Strings(set.Allow), maps.Keys(set.Packages))
	_, is := set.Packages[rules.ClosestImport(patterns, path)]

	return is
}

// has reports whether a list of kinds has one. Without a list, it is about the usual ones.
func has(list []string, kind string) bool {
	if list == nil {
		list = usualKinds
	}

	return slices.Contains(list, kind)
}

// place finds the patterns for the files of a filter and reports whether there are any.
func (p *plan) place(f *filter) bool {
	if f.globs != nil || f.placed {
		return f.globs != nil
	}

	f.placed = true

	all := p.project.matched(f, f.re)
	if !slices.Contains(all, true) {
		if f.text != "" && !slices.Contains(p.unused, f.text) {
			p.unused = append(p.unused, f.text)
		}
	} else if f.globs = p.project.globs(f, all); f.globs == nil {
		p.note("exclusions", "no pattern here has the same files as %s", f.text)
	}

	return f.globs != nil
}

// excluded reports whether nothing is checked in the files of a filter.
func (p *plan) excluded(f *filter) bool {
	return !slices.ContainsFunc(f.globs, func(glob string) bool { return !slices.Contains(p.files.Exclude, glob) })
}

// linterConfig returns the rules that do the same as the items, and those for some files.
func (p *plan) linterConfig(preset string) rules.LinterConfig {
	cfg := rules.LinterConfig{Preset: preset, Rules: rules.RuleSet{}}
	byRule := map[string][]item{}
	placed := func(filters []*filter) (all []*filter) {
		for _, f := range filters {
			if p.place(f) && !p.excluded(f) {
				all = append(all, f)
			}
		}

		return all
	}

	var items []item

	for _, it := range p.items {
		somewhere := it.only != nil
		it.only, it.except = placed(it.only), placed(it.except)

		if !somewhere || it.only != nil {
			items = append(items, it)
			byRule[it.rule] = append(byRule[it.rule], it)
		}
	}

	p.items = items

	for _, name := range slices.Sorted(maps.Keys(config.PresetRules(preset))) {
		if p.off[name] && byRule[name] == nil {
			cfg.Rules[name] = &off
		}
	}

	for _, name := range slices.Sorted(maps.Keys(byRule)) {
		p.addRule(&cfg, name, byRule[name])
	}

	cfg.Overrides = joined(cfg.Overrides)

	return cfg
}

var off = rules.RuleConfig{Severity: rules.SeverityOff}

// patch is what a rule has in the files of a pattern.
type patch struct {
	glob string
	set  int // the index of the settings
}

// addRule adds a rule to a config, and overrides for the files where not all of its items apply.
func (p *plan) addRule(cfg *rules.LinterConfig, name string, items []item) {
	l := newLayers(p.project, items)
	if base := &l.settings[0]; base.Severity != rules.SeverityOff {
		cfg.Rules[name] = base
	}

	for _, patch := range l.patches() {
		at := -1

		for i, over := range cfg.Overrides {
			_, placed := over.Rules[name]

			switch {
			case at < 0 && over.Files[0] == patch.glob:
				at = i
			case placed && p.project.of(over.Files[0]).meets(p.project.of(patch.glob)):
				at = -1 // it goes after this one, as the last one counts
			}
		}

		if at < 0 {
			at = len(cfg.Overrides)
			cfg.Overrides = append(cfg.Overrides, rules.Override{Files: []string{patch.glob}, Rules: rules.RuleSet{}})
		}

		cfg.Overrides[at].Rules[name] = &l.settings[patch.set]
	}

	if l.wrong > 0 {
		p.note(items[0].from, "%s of several of its lists: only the last one counts here", plural(l.wrong, "file"))
	}
}

// layers finds the patterns, and their order, with which each file gets the settings of the items
// that are for it. In a config, the last pattern that has a file counts.
type layers struct {
	project *project
	items   []item
	globs   []string
	// settings are the different ones that files need. The first is for those that no pattern has.
	settings []rules.RuleConfig
	want     []int // the settings of each file
	wrong    int   // how many files get others
}

func newLayers(p *project, items []item) *layers {
	l := &layers{project: p, items: items, want: make([]int, len(p.there))}

	for i := range items {
		for _, f := range slices.Concat(items[i].only, items[i].except) {
			for _, glob := range f.globs {
				if !slices.Contains(l.globs, glob) {
					l.globs = append(l.globs, glob)
				}
			}
		}
	}

	l.wanted(func(string) bool { return false })

	seen := map[string]int{} // by the patterns that have a file

	for file := range l.want {
		in := make([]byte, len(l.globs))
		for i, glob := range l.globs {
			if p.of(glob)[file] {
				in[i] = 1
			}
		}

		set, ok := seen[string(in)]
		if !ok {
			set = l.wanted(func(glob string) bool { return p.of(glob)[file] })
			seen[string(in)] = set
		}

		l.want[file] = set
	}

	return l
}

// wanted returns the index of the settings for a file that the patterns for which in is true have.
func (l *layers) wanted(in func(glob string) bool) int {
	set := off
	has := func(filters []*filter) bool {
		return slices.ContainsFunc(filters, func(f *filter) bool { return slices.ContainsFunc(f.globs, in) })
	}

	for i := range l.items {
		it := &l.items[i]

		switch applies := (it.only == nil || has(it.only)) && !has(it.except); {
		case !applies:
		case set.Severity == rules.SeverityOff:
			set = it.set
		default:
			set = strictest(set, it.set)
		}
	}

	i := slices.IndexFunc(l.settings, func(other rules.RuleConfig) bool { return reflect.DeepEqual(set, other) })
	if i < 0 {
		i = len(l.settings)
		l.settings = append(l.settings, set)
	}

	return i
}

// patches returns the patterns in their order. The last one is any whose files all need the same, the
// one before it any with which that goes for its other files, and so on.
func (l *layers) patches() (all []patch) {
	placed := make(fileSet, len(l.want))

	for len(l.globs) > 0 {
		i := len(l.globs) - 1
		set, same := l.needs(l.globs[i], placed)

		for ; !same && i > 0; i-- {
			set, same = l.needs(l.globs[i-1], placed)
		}

		if !same && l.cross(placed) {
			continue
		}

		all = append(all, patch{l.globs[i], set})

		for file, in := range l.project.of(l.globs[i]) {
			placed[file] = placed[file] || in
		}

		l.globs = slices.Delete(l.globs, i, i+1)
	}

	slices.Reverse(all)

	return l.changes(all)
}

// needs returns the settings of the files of a pattern that are not placed yet, and whether all of
// them need the same.
func (l *layers) needs(glob string, placed fileSet) (set int, same bool) {
	set = -1

	for file, in := range l.project.of(glob) {
		switch {
		case !in || placed[file]:
		case set < 0:
			set = l.want[file]
		case set != l.want[file]:
			return set, false
		}
	}

	if set < 0 { // it is for files to come
		set = l.wanted(func(other string) bool { return other == glob })
	}

	return set, true
}

// cross adds a pattern for the files that two of the others both have, such as the tests of a folder,
// and reports whether there is one that it did not have.
func (l *layers) cross(placed fileSet) bool {
	for _, dir := range l.globs {
		for _, name := range l.globs {
			if dir == name || strings.Contains(name, "/") {
				continue
			}

			glob := strings.TrimSuffix(dir, "/") + "/**/" + name
			if !strings.Contains(strings.TrimSuffix(dir, "/"), "/") {
				glob = "**/" + glob
			}

			glob = strings.TrimPrefix(glob, "/")
			in, named := l.project.of(dir), l.project.of(name)
			both := l.project.set(func(i int) bool { return in[i] && named[i] && !placed[i] })

			if !slices.Contains(l.globs, glob) && slices.Contains(both, true) && both.within(l.project.of(glob)) {
				l.globs = append(l.globs, glob)
				return true
			}
		}
	}

	return false
}

// changes returns the patches without those that change nothing, and counts the files that get the
// wrong settings.
func (l *layers) changes(all []patch) (needed []patch) {
	got := make([]int, len(l.want))

	for _, patch := range all {
		set := l.project.of(patch.glob)
		changed := patch.set != 0 && !slices.Contains(set, true)

		for file, in := range set {
			if in && got[file] != patch.set {
				got[file], changed = patch.set, true
			}
		}

		if changed {
			needed = append(needed, patch)
		}
	}

	for file := range got {
		if got[file] != l.want[file] {
			l.wrong++
		}
	}

	return needed
}

// joined returns the overrides with those that have the same rules in one, unless another one
// between them is about these rules too.
func joined(all []rules.Override) []rules.Override {
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			if reflect.DeepEqual(all[i].Rules, all[j].Rules) {
				all[i].Files = append(all[i].Files, all[j].Files...)
				all = slices.Delete(all, j, j+1)
				j--

				continue
			}

			if shared(all[i].Rules, all[j].Rules) {
				break
			}
		}
	}

	return all
}

func shared(a, b rules.RuleSet) bool {
	for name := range a {
		if _, ok := b[name]; ok {
			return true
		}
	}

	return false
}
