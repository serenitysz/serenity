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
	"github.com/serenitysz/serenity/internal/version"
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
	From    string `json:"from,omitempty"`
	Output  string `json:"output"`
	Written bool   `json:"written"`
	// Config is nil when only the comments were left to migrate, and so are the rest but Comments.
	Config *newConfig `json:"config,omitempty"`
	Rules  []match    `json:"rules"`
	// Differences are the parts that are not the same here.
	Differences []note `json:"differences"`
	// Similar has what --similar would add, and Unmatched what only the other linter does. With
	// OthersUnmatched, so are the rest of its rules, which its config turns on without naming them.
	Similar         []match   `json:"similar"`
	Unmatched       []string  `json:"unmatched"`
	OthersUnmatched bool      `json:"othersUnmatched"`
	Comments        *comments `json:"comments"`

	opts *Options
	root string // the folder that the paths of the config are for
}

// match is a rule of the other linter and the one here that takes its place.
type match struct {
	From string `json:"from"`
	Rule string `json:"rule"`

	about []string // its settings, for the report
}

func newEmptyReport(opts *Options) *report {
	return &report{
		Version: schemaVersion, Serenity: version.Version, From: opts.Path, Output: opts.Output,
		Rules: []match{}, Differences: []note{}, Similar: []match{}, Unmatched: []string{}, opts: opts, root: ".",
	}
}

// fill puts what a plan comes to in the report.
func (r *report) fill(p *plan, preset string) {
	r.Config = new(p.config(preset))

	for i := range p.items {
		it := &p.items[i]
		if n := len(r.Rules); n > 0 && r.Rules[n-1].From == it.from && r.Rules[n-1].Rule == it.rule {
			r.Rules[n-1].about = []string{plural(count(p.items, it), "list")}
			continue
		}

		r.Rules = append(r.Rules, match{it.from, it.rule, it.about()})
	}

	for _, from := range p.alike {
		_, similar := replacing(from)
		for _, rule := range similar {
			r.Similar = append(r.Similar, match{From: from, Rule: rule.Name})
		}
	}

	if len(p.unused) > 0 {
		p.note("exclusions", "these match no file, left out: %s", strings.Join(p.unused, ", "))
	}

	slices.Sort(p.unmatched)
	r.Unmatched = append(r.Unmatched, slices.Compact(p.unmatched)...)
	r.OthersUnmatched = p.others
	r.Differences = append(r.Differences, p.notes...)
}

// count returns how many items are for the same rules as it.
func count(items []item, it *item) (n int) {
	for i := range items {
		if items[i].from == it.from && items[i].rule == it.rule {
			n++
		}
	}

	return n
}

// about returns the settings of an item in a few words.
func (it *item) about() (all []string) {
	set := it.set

	for _, list := range []struct {
		long int
		noun string
	}{{len(set.Packages), "package"}, {len(set.Kinds), "kind"}, {len(set.Patterns), "pattern"}} {
		if list.long > 0 {
			all = append(all, plural(list.long, list.noun))
		}
	}

	set.Packages, set.Kinds, set.Patterns = nil, nil, nil

	if ends := strings.Count(set.Pattern, `\n`); ends > 0 { // a header can be a whole license
		all = append(all, "pattern of "+plural(ends+1, "line"))
		set.Pattern = ""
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
	if len(r.Rules) > 0 || r.opts.Preset != config.NoPreset {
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
	if r.Config != nil {
		r.printResult(s)
	}

	if r.opts.Comments {
		r.printComments(s)
	}

	fmt.Fprintln(s)

	if r.Config != nil {
		r.printTable(s)
		r.printRest(s)
	}

	if r.opts.Comments {
		r.printLeft(s)
	}

	r.printCommands(s)
}

// printResult writes which config came of which other one.
func (r *report) printResult(s render.Screen) {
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
}

// printComments writes how many comments changed, or would.
func (r *report) printComments(s render.Screen) {
	found := plural(r.Comments.Total, "comment") + " in " + plural(r.Comments.Files, "file")

	switch {
	case r.Comments.Total == 0:
		s.Info("no comments to change")
	case r.Comments.Written:
		s.Done("changed %s", found)
	default:
		s.Info("would change %s", found)
	}
}

// printLeft writes where the comments are that stay as they are.
func (r *report) printLeft(s render.Screen) {
	var idle, inexact []string

	for _, left := range r.Comments.Left {
		if place := fmt.Sprintf("%s:%d", left.Path, left.Line); left.Rules == nil {
			idle = append(idle, place)
		} else {
			inexact = append(inexact, place)
		}
	}

	for _, stay := range []struct {
		say    func(format string, args ...any)
		why    string
		places []string
	}{
		{s.Warn, "ours would not hide the same", inexact},
		{s.Info, "Serenity finds nothing there", idle},
	} {
		if len(stay.places) > 0 {
			stay.say("left alone, as %s:", stay.why)
			fmt.Fprintf(s, "  %s\n\n", render.Wrap(r.listed(stay.places), "  "))
		}
	}
}

// listed returns names as a list, which is short unless --verbose is set.
func (r *report) listed(names []string) string {
	if n := len(names) - maxListed; n > 1 && !r.opts.Verbose {
		names = append(names[:maxListed:maxListed], fmt.Sprintf("and %d more (--verbose)", n))
	}

	return strings.Join(names, ", ")
}

// printTable writes each rule with the one that takes its place, and what is not the same.
func (r *report) printTable(s render.Screen) {
	width := 0
	for _, match := range r.Rules {
		width = max(width, len(r.short(match.From)))
	}

	for i, match := range r.Rules {
		name, about := r.short(match.From), ""
		if i > 0 && r.Rules[i-1].From == match.From {
			name = "" // one more rule for the one above
		}

		if len(match.about) > 0 {
			about = s.Paint(" • "+strings.Join(match.about, " • "), render.Gray)
		}

		fmt.Fprintf(s, "  %-*s  %s%s\n", width, name, s.Paint(match.Rule, render.Bold), about)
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

	similar = slices.Compact(similar) // one there can be close to two here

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

	if r.OthersUnmatched {
		names = append(names, "the others that it turns on")
	}

	if len(similar) > 0 {
		s.Info("only similar here: %s", strings.Join(similar, ", "))
	}

	if len(names) > 0 {
		s.Info("no match here, keep them in %s:", r.title())
		fmt.Fprintf(s, "  %s\n", render.Wrap(r.listed(names), "  "))
	}

	switch {
	case len(similar)+len(names) > 0:
		fmt.Fprintln(s)
	case r.From != "" && !slices.ContainsFunc(r.Differences, func(n note) bool { return n.About == unread }):
		s.Info("nothing else is on in %s, so it can go\n", r.From)
	}
}

func (r *report) printCommands(s render.Screen) {
	force := ""
	if !r.opts.Force && isFile(r.Output) {
		force = " --force"
	}

	again := strings.Replace(r.opts.Again, " --dry-run", "", 1)

	switch {
	case r.Written || r.Config == nil && !r.opts.DryRun:
		s.Command("check", "serenity check"+config.Flag(r.Output)+" ./...")
	case r.Config == nil:
		s.Command("change", again)
	case r.opts.DryRun:
		s.Command("create", again+force)
	}

	if n := r.Comments.Total; n > 0 && !r.opts.Comments && r.Output != Stdout {
		again += force
		if r.Written {
			again = r.opts.found()
		}

		s.Detail("comments", s.Paint(again+" --comments", render.Bold), "", " • "+plural(n, "comment"))
	}

	if len(r.Similar) > 0 && r.Config != nil {
		s.Command("similar", r.opts.Again+" --similar"+force)
	}
}

// found returns the command that finds both configs, once there is one of Serenity.
func (o *Options) found() string {
	command := "serenity migrate"

	for _, arg := range []struct{ flag, value string }{{" ", o.Linter}, {" --path ", o.Path}, {" -o ", o.Output}} {
		if arg.value != "" {
			command += arg.flag + render.Quote(arg.value)
		}
	}

	return command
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
