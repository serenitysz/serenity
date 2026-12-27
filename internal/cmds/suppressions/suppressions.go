// Package suppressions implements the serenity suppressions command.
package suppressions

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"slices"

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

// Print writes the suppressions of each file under its path, and their total.
func (d *answer) Print(s render.Screen) {
	if d.Summary.Total == 0 {
		fmt.Fprintln(s, "No suppressions found")
		return
	}

	for i := 0; i < len(d.Suppressions); {
		path := d.Suppressions[i].Path
		fmt.Fprintln(s, path)

		var rows [][]render.Cell

		for ; i < len(d.Suppressions) && d.Suppressions[i].Path == path; i++ {
			sup := &d.Suppressions[i]
			at, reason := fmt.Sprintf("%d:%d", sup.Line, sup.Column), cmp.Or(sup.Reason, "(no reason)")
			rows = append(rows, []render.Cell{{Text: at}, {Text: sup.Rule}, {Text: sup.Scope}, {Text: reason}})
		}

		s.Table(rows)
	}

	fmt.Fprintf(s, "\n%s in %s", count(d.Summary.Total, "suppression"), count(d.Summary.Files, "file"))

	if d.Summary.WithoutReason > 0 {
		fmt.Fprintf(s, ", %d without a reason", d.Summary.WithoutReason)
	}

	fmt.Fprintln(s)
}

func count(n int, name string) string {
	if n == 1 {
		return "1 " + name
	}

	return fmt.Sprintf("%d %ss", n, name)
}
