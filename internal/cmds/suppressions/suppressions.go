// Package suppressions implements the serenity suppressions command.
package suppressions

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/cmds/check"
	"github.com/serenitysz/serenity/internal/cmds/document"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

// schemaVersion changes when a field of the JSON document is renamed or removed.
const schemaVersion = 1

// Options are the flags of serenity suppressions.
type Options struct {
	Format     string
	ConfigPath string
	Rules      []string
}

type answer struct {
	Version      int             `json:"version"`
	Serenity     string          `json:"serenity"`
	Suppressions []suppression   `json:"suppressions"`
	Summary      summary         `json:"summary"`
	Error        json.RawMessage `json:"error,omitempty"` // about the folders that it left out
}

type suppression struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	Rule      string `json:"rule"`
	Scope     string `json:"scope"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
	Reason    string `json:"reason"`
	Until     string `json:"until"` // the last day that it is for, or ""
	Expired   bool   `json:"expired"`
}

type summary struct {
	Total         int `json:"total"`
	Files         int `json:"files"`
	WithoutReason int `json:"withoutReason"`
	Expired       int `json:"expired"`
}

// Run writes the suppressions in the files that args name to w. Like serenity check, it leaves the folders out
// whose configs have problems, and returns the error about them at the end.
func Run(w io.Writer, args []string, opts Options) error {
	var leftOut error

	err := document.Write(w, opts.Format, "", func() (document.Document, error) {
		doc, err := list(args, opts)
		if doc == nil {
			return nil, err
		}

		leftOut = err

		return doc, nil
	})
	if err == nil {
		err = leftOut
	}

	return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
}

// list returns no answer when there is nothing to say but the error.
func list(args []string, opts Options) (*answer, error) {
	for _, name := range opts.Rules {
		if _, err := check.FindRule(name); err != nil {
			return nil, err
		}
	}

	targets, err := check.ResolveTargets(args)
	if err != nil {
		return nil, err
	}

	cfg, configs, err := check.LoadConfig(opts.ConfigPath)
	if err != nil {
		return nil, err
	}

	files, err := linter.New(cfg, linter.Options{Configs: configs}).Suppressions(targets)
	doc := newAnswer(files, opts.Rules)

	if err != nil {
		doc.Error = check.JSONError(err)
	}

	return doc, err
}

// newAnswer keeps the suppressions of only the rules named, or of all without any.
func newAnswer(files []linter.FileSuppressions, only []string) *answer {
	doc := &answer{Version: schemaVersion, Serenity: version.Version, Suppressions: []suppression{}}
	cwd, _ := os.Getwd()
	today := rules.Today()

	for _, file := range files {
		path, before := rules.RelPath(cwd, file.Path), len(doc.Suppressions)

		for i := range file.List {
			sup := &file.List[i]
			if len(only) > 0 && !slices.Contains(only, sup.Rule) {
				continue
			}

			found := suppression{
				Path: path, Line: sup.Line, Column: sup.Column, Rule: sup.Rule, Scope: sup.Scope.String(),
				StartLine: sup.From, EndLine: sup.To, Reason: sup.Reason,
			}

			if sup.Until != 0 {
				found.Until, found.Expired = sup.Until.String(), sup.Until < today
			}

			doc.Suppressions = append(doc.Suppressions, found)

			if found.Reason == "" {
				doc.Summary.WithoutReason++
			}

			if found.Expired {
				doc.Summary.Expired++
			}
		}

		if len(doc.Suppressions) > before {
			doc.Summary.Files++
		}
	}

	doc.Summary.Total = len(doc.Suppressions)

	return doc
}

// Print writes the suppressions of each file under its path, as their comments have them, and the total.
func (d *answer) Print(s render.Screen) {
	if d.Summary.Total == 0 {
		s.Info("no suppressions")
		return
	}

	var (
		rows = make([][]render.Cell, 0, len(d.Suppressions))
		path string
		link = check.FileLinks(s)
	)

	for i := range d.Suppressions {
		sup := &d.Suppressions[i]

		if sup.Path != path {
			if path = sup.Path; i > 0 {
				rows = append(rows, nil)
			}

			rows = append(rows, []render.Cell{{Text: path, Style: s.Style(render.Bold)}})
		}

		rows = append(rows, []render.Cell{
			{Text: strconv.Itoa(sup.Line) + ":" + strconv.Itoa(sup.Column), Style: func(at string) string {
				return s.Paint(link(at, sup.Path, sup.Line, sup.Column), render.Gray)
			}},
			commentCell(s, sup),
		})
	}

	s.Table(rows)
	fmt.Fprintln(s)

	total := count(d.Summary.Total, "suppression") + " in " + count(d.Summary.Files, "file")
	say := s.Info

	for _, wrong := range []struct {
		n    int
		what string
	}{{d.Summary.Expired, "expired"}, {d.Summary.WithoutReason, "without a reason"}} {
		if wrong.n > 0 {
			total, say = total+", "+strconv.Itoa(wrong.n)+" "+wrong.what, s.Warn
		}
	}

	say("%s", total)
}

// commentCell has what the comment of a suppression says: the rule, what it covers when that is more than
// a line, its last day and the reason.
func commentCell(s render.Screen, sup *suppression) render.Cell {
	const expired = "expired"

	var about []string

	if sup.Scope != rules.ScopeLine.String() {
		about = append(about, sup.Scope)
	}

	if sup.Until != "" {
		about = append(about, "until "+sup.Until)
	}

	if sup.Expired {
		about = append(about, expired)
	}

	text := sup.Rule
	if about != nil {
		text += " (" + strings.Join(about, ", ") + ")"
	}

	return render.Cell{Text: text + ": " + cmp.Or(sup.Reason, "no reason"), Style: func(text string) string {
		// Some of the blanks are line breaks by now. The first colon is the one before the reason.
		about, reason, _ := strings.Cut(text[len(sup.Rule):], ":")
		about, end, _ := strings.Cut(about, expired)
		text = s.Paint(s.Link(sup.Rule, version.RuleDocsURL(sup.Rule)), render.Blue) + s.Paint(about, render.Gray)

		if sup.Expired {
			text += s.Paint(expired, render.Yellow)
		}

		if text += s.Paint(end+":", render.Gray); sup.Reason == "" {
			reason = s.Paint(reason, render.Yellow)
		}

		return text + reason
	}}
}

func count(n int, name string) string {
	if n == 1 {
		return "1 " + name
	}

	return fmt.Sprintf("%d %ss", n, name)
}
