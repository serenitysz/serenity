// Package suppressions implements the serenity suppressions command.
package suppressions

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"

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
	Version      int           `json:"version"`
	Serenity     string        `json:"serenity"`
	Suppressions []suppression `json:"suppressions"`
	Summary      summary       `json:"summary"`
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
}

type summary struct {
	Total         int `json:"total"`
	Files         int `json:"files"`
	WithoutReason int `json:"withoutReason"`
}

// Run writes the suppressions in the files that args name to w.
func Run(w io.Writer, args []string, opts Options) error {
	return document.Write(w, opts.Format, "", func() (document.Document, error) {
		doc, err := list(args, opts)
		if err != nil {
			return nil, err
		}

		return doc, nil
	})
}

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

	cfg, err := check.LoadConfig(opts.ConfigPath)
	if err != nil {
		return nil, err
	}

	files, err := linter.New(cfg, linter.Options{MaxFileSize: cfg.Files.MaxSize}).Suppressions(targets)
	if err != nil {
		return nil, err
	}

	return newAnswer(files, opts.Rules), nil
}

// newAnswer keeps the suppressions of only the rules named, or of all without any.
func newAnswer(files []linter.FileSuppressions, only []string) *answer {
	doc := &answer{Version: schemaVersion, Serenity: version.Version, Suppressions: []suppression{}}
	cwd, _ := os.Getwd()

	for _, file := range files {
		path, before := rules.RelPath(cwd, file.Path), len(doc.Suppressions)

		for i := range file.List {
			sup := &file.List[i]
			if len(only) > 0 && !slices.Contains(only, sup.Rule) {
				continue
			}

			doc.Suppressions = append(doc.Suppressions, suppression{
				Path: path, Line: sup.Line, Column: sup.Column, Rule: sup.Rule, Scope: sup.Scope.String(),
				StartLine: sup.From, EndLine: sup.To, Reason: sup.Reason,
			})

			if sup.Reason == "" {
				doc.Summary.WithoutReason++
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
	if n := d.Summary.WithoutReason; n > 0 {
		s.Warn("%s, %d without a reason", total, n)
	} else {
		s.Info("%s", total)
	}
}

// commentCell has what the comment of a suppression says: the rule, what it covers when that is more than
// a line, and the reason.
func commentCell(s render.Screen, sup *suppression) render.Cell {
	scope, reason, color := ": ", sup.Reason, ""
	if sup.Scope != rules.ScopeLine.String() {
		scope = " (" + sup.Scope + "): "
	}

	if reason == "" {
		reason, color = "no reason", render.Yellow
	}

	return render.Cell{Text: sup.Rule + scope + reason, Style: func(text string) string {
		rest := text[len(sup.Rule):]
		rule := s.Link(sup.Rule, version.RuleDocsURL(sup.Rule))

		return s.Paint(rule, render.Blue) + s.Paint(rest[:len(scope)], render.Gray) + s.Paint(rest[len(scope):], color)
	}}
}

func count(n int, name string) string {
	if n == 1 {
		return "1 " + name
	}

	return fmt.Sprintf("%d %ss", n, name)
}
