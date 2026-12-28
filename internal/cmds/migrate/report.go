package migrate

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
)

const (
	// schemaVersion changes when a field of the JSON document is renamed or removed.
	schemaVersion = 1
	// maxListed is how many names of a list the report shows without --verbose.
	maxListed = 12
	// maxOneLine is how long an object or a list of the config can be to take only one line.
	maxOneLine = 80
)

// report says what came of the config of another linter.
type report struct {
	Version  int    `json:"version"`
	Serenity string `json:"serenity"`
	Linter   string `json:"linter"`
	// From is the config of the linter. Without one, this is about what the linter does by default.
	From    string    `json:"from,omitempty"`
	Output  string    `json:"output"`
	Written bool      `json:"written"`
	Config  newConfig `json:"config"`
	Rules   []match   `json:"rules"`
	// Differences are the parts that are not the same here.
	Differences []note `json:"differences"`
	// Similar has what --similar would add, and Unmatched what only the other linter does. With
	// OthersUnmatched, so are the rest of its rules, which its config turns on without naming them.
	Similar         []match  `json:"similar"`
	Unmatched       []string `json:"unmatched"`
	OthersUnmatched bool     `json:"othersUnmatched"`

	opts *Options
}

// match is a rule of the other linter and the one here that takes its place.
type match struct {
	From string `json:"from"`
	Rule string `json:"rule"`

	about []string // its settings, for the report
}

// fill puts what a plan comes to in the report.
func (r *report) fill(p *plan, preset string) {
	r.Config = p.config(preset)
	r.Rules, r.Similar, r.Unmatched = []match{}, []match{}, []string{}

	for i := range p.items {
		it := &p.items[i]
		if n := len(r.Rules); n > 0 && r.Rules[n-1].From == it.from {
			r.Rules[n-1].about = []string{plural(count(p.items, it.from), "list")}
			continue
		}

		r.Rules = append(r.Rules, match{it.from, it.rule, it.about()})
	}

	for _, from := range p.alike {
		rule, _ := replacing(from)
		r.Similar = append(r.Similar, match{From: from, Rule: rule.Name})
	}

	if len(p.unused) > 0 {
		p.note("exclusions", "these match no file, left out: %s", strings.Join(p.unused, ", "))
	}

	slices.Sort(p.unmatched)
	r.Unmatched = append(r.Unmatched, slices.Compact(p.unmatched)...)
	r.OthersUnmatched = p.others
	r.Differences = append([]note{}, p.notes...)
}

func count(items []item, from string) (n int) {
	for i := range items {
		if items[i].from == from {
			n++
		}
	}

	return n
}

// about returns the settings of an item in a few words.
func (it *item) about() (all []string) {
	set := it.set

	if set.Packages != nil {
		all = append(all, plural(len(set.Packages), "package"))
		set.Packages = nil
	}

	if text := set.Settings(); text != "" {
		all = append(all, text)
	}

	for _, files := range []struct {
		word    string
		filters []*filter
	}{{"in", it.only}, {"not in", it.except}} {
		var globs []string
		for _, f := range files.filters {
			globs = append(globs, f.globs...)
		}

		slices.Sort(globs)

		switch globs = slices.Compact(globs); len(globs) {
		case 0:
		case 1:
			all = append(all, files.word+" "+globs[0])
		default:
			all = append(all, files.word+" "+plural(len(globs), "pattern"))
		}
	}

	return all
}

// check returns an error when the config would do nothing.
func (r *report) check() error {
	if len(r.Rules) > 0 || r.opts.Preset != "none" {
		return nil
	}

	hint := "serenity init creates a config with the rules that most projects want"
	if len(r.Similar) > 0 {
		hint = fmt.Sprintf("add --similar to turn on %s, which is close to %s", r.Similar[0].Rule, r.Similar[0].From)
	}

	return exception.WithHint(exception.CommandError("no rule here does what %s has on", r.source()), hint)
}

// source returns where the rules come from.
func (r *report) source() string { return cmp.Or(r.From, "the defaults of "+r.title()) }

// title is the name of the linter in a sentence.
func (r *report) title() string {
	if r.Linter == revive {
		return "Revive"
	}

	return r.Linter
}

// Print writes the report for people.
func (r *report) Print(s render.Screen) {
	on := map[string]bool{} // several rules there can be the same one here
	for _, match := range r.Rules {
		on[match.Rule] = true
	}

	result := "from " + r.source() + ", with " + plural(len(on), "rule")

	switch {
	case r.Written:
		s.Done("created %s %s", r.Output, result)
	case r.Output == Stdout:
		s.Done("printed a config %s", result)
	case isFile(r.Output):
		s.Info("would overwrite %s %s", r.Output, result)
	default:
		s.Info("would create %s %s", r.Output, result)
	}

	fmt.Fprintln(s)
	r.printTable(s)
	r.printRest(s)
	r.printCommands(s)
}

// printTable writes each rule with the one that takes its place, and what is not the same.
func (r *report) printTable(s render.Screen) {
	width := 0
	for _, match := range r.Rules {
		width = max(width, len(r.short(match.From)))
	}

	for _, match := range r.Rules {
		about := ""
		if len(match.about) > 0 {
			about = s.Paint(" • "+strings.Join(match.about, " • "), render.Gray)
		}

		fmt.Fprintf(s, "  %-*s  %s%s\n", width, r.short(match.From), s.Paint(match.Rule, render.Bold), about)
	}

	if n := len(r.Config.Files.Exclude); n > 0 {
		fmt.Fprintf(s, "  %-*s  files.exclude%s\n", width, "exclusions", s.Paint(" • "+plural(n, "pattern"), render.Gray))
	}

	fmt.Fprintln(s)

	if len(r.Differences) == 0 {
		return
	}

	s.Warn("%s", plural(len(r.Differences), "difference"))

	width = 0
	for _, note := range r.Differences {
		width = max(width, len(r.short(note.About)))
	}

	indent := strings.Repeat(" ", width+len("    "))
	for _, note := range r.Differences {
		fmt.Fprintf(s, "  %-*s  %s\n", width, r.short(note.About), render.Wrap(note.Text, indent))
	}

	fmt.Fprintln(s)
}

// short returns a rule by the name that it has in the config of its linter.
func (r *report) short(from string) string {
	if r.Linter == revive {
		return strings.TrimPrefix(from, revive+" ")
	}

	return from
}

// printRest writes what the other linter does and this config does not.
func (r *report) printRest(s render.Screen) {
	var similar, names []string
	for _, match := range r.Similar {
		similar = append(similar, r.short(match.From))
	}

	inRevive := 0

	for _, name := range r.Unmatched {
		if r.Linter != revive && strings.HasPrefix(name, revive+" ") {
			inRevive++
		} else {
			names = append(names, r.short(name))
		}
	}

	if inRevive > 0 {
		names = append(names, revive+" ("+plural(inRevive, "rule")+")")
	}

	if n := len(names) - maxListed; n > 1 && !r.opts.Verbose {
		names = append(names[:maxListed], fmt.Sprintf("and %d more (--verbose)", n))
	}

	if r.OthersUnmatched {
		names = append(names, "the others that it turns on")
	}

	if len(similar) > 0 {
		s.Info("only similar here: %s", strings.Join(similar, ", "))
	}

	if len(names) > 0 {
		s.Info("no match here, keep them in %s:", r.title())
		fmt.Fprintf(s, "  %s\n", render.Wrap(strings.Join(names, ", "), "  "))
	}

	switch {
	case len(similar)+len(names) > 0:
		fmt.Fprintln(s)
	case len(r.Differences) == 0 && r.From != "":
		s.Info("nothing else is on in %s, so it can go\n", r.From)
	}
}

func (r *report) printCommands(s render.Screen) {
	force := ""
	if !r.opts.Force && isFile(r.Output) {
		force = " --force"
	}

	switch {
	case r.Written:
		s.Command("check", "serenity check"+config.Flag(r.Output)+" ./...")
	case r.opts.DryRun:
		s.Command("create", strings.Replace(r.opts.Again, " --dry-run", "", 1)+force)
	}

	if len(r.Similar) > 0 {
		s.Command("similar", r.opts.Again+" --similar"+force)
	}
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return fmt.Sprint(n, " ", noun, "s")
}

// format returns the config as a file has it: with tabs, and with short objects and lists on one line.
func (c *newConfig) format() []byte {
	var compact, b bytes.Buffer

	// A leaf is a list, or an object from the settings of a rule on, without others inside.
	leaf := regexp.MustCompile(`(?:\{\n\t{4,}|\[\n\t{3,})(?:"(?:[^"\\]|\\.)*"|[^{}\[\]"])*[}\]]`)
	lineBreak := regexp.MustCompile(`\n\t*`)
	out := json.NewEncoder(&compact)
	out.SetEscapeHTML(false)

	_ = out.Encode(c)                              // it has nothing that JSON does not
	_ = json.Indent(&b, compact.Bytes(), "", "\t") // it is JSON

	return leaf.ReplaceAllFunc(b.Bytes(), func(part []byte) []byte {
		line := lineBreak.ReplaceAll(part, []byte(" "))

		if line[0] == '[' {
			line = slices.Concat([]byte("["), bytes.TrimSpace(line[1:len(line)-1]), []byte("]"))
		}

		if len(line) > maxOneLine {
			return part
		}

		return line
	})
}
