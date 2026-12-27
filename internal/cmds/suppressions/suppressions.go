// Package suppressions implements the serenity suppressions command.
package suppressions

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/serenitysz/serenity/internal/cmds/check"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

// schemaVersion changes when a field of the JSON document is renamed or removed.
const schemaVersion = 1

const (
	formatPretty = "pretty"
	formatJSON   = "json"
)

// Options are the flags of serenity suppressions.
type Options struct {
	Format     string
	ConfigPath string
	Rules      []string
}

type document struct {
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
	if opts.Format != formatPretty && opts.Format != formatJSON {
		return exception.WithHint(exception.CommandError("unknown output format %q", opts.Format), "use pretty or json")
	}

	doc, err := list(args, opts)
	if err != nil {
		if opts.Format == formatJSON {
			_ = check.WriteJSONError(w, err)
		}

		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	if opts.Format == formatJSON {
		err = json.NewEncoder(w).Encode(doc)
	} else {
		err = doc.write(w)
	}

	if err != nil {
		return exception.InternalError("could not write the output: %w", err)
	}

	return nil
}

func list(args []string, opts Options) (*document, error) {
	if err := checkRules(opts.Rules); err != nil {
		return nil, err
	}

	targets, err := check.ResolveTargets(args)
	if err != nil {
		return nil, err
	}

	cfg, err := check.LoadConfig(opts.ConfigPath)
	if err != nil {
		return nil, err
	}

	files, err := linter.New(cfg, linter.Options{MaxFileSize: cfg.GetMaxFileSize()}).Suppressions(targets)
	if err != nil {
		return nil, err
	}

	return newDocument(files, opts.Rules), nil
}

// checkRules returns an error for a name that is not a rule.
func checkRules(names []string) error {
	known := rules.LintRules()

	for _, name := range names {
		if slices.Contains(known, name) {
			continue
		}

		hint := "the rules are in " + version.DocsURL + "docs/rules"
		if closest := rules.ClosestRule(name); closest != "" {
			hint = "did you mean " + closest + "?"
		}

		return exception.WithHint(exception.CommandError("unknown rule %q in --rule", name), hint)
	}

	return nil
}

// newDocument keeps the suppressions of only the rules named, or of all without any.
func newDocument(files []linter.FileSuppressions, only []string) *document {
	doc := &document{Version: schemaVersion, Serenity: version.Version, Suppressions: []suppression{}}
	cwd, _ := os.Getwd()

	for _, file := range files {
		path, before := rules.ExcludePath(cwd, file.Path), len(doc.Suppressions)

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

// write writes the suppressions of each file under its path, and their total.
func (d *document) write(w io.Writer) error {
	if d.Summary.Total == 0 {
		_, err := io.WriteString(w, "No suppressions found\n")
		return err // @serenity-ignore no-unwrapped-errors: the caller says what failed
	}

	var b strings.Builder

	const columnGap = 2

	table := tabwriter.NewWriter(&b, 0, 0, columnGap, ' ', 0)
	path := ""

	for i := range d.Suppressions {
		sup := &d.Suppressions[i]
		if sup.Path != path {
			path = sup.Path
			fmt.Fprintf(table, "%s\n", path)
		}

		reason := sup.Reason
		if reason == "" {
			reason = "(no reason)"
		}

		fmt.Fprintf(table, "  %d:%d\t%s\t%s\t%s\n", sup.Line, sup.Column, sup.Rule, sup.Scope, reason)
	}

	_ = table.Flush() // a strings.Builder takes everything

	fmt.Fprintf(&b, "\n%s in %s", count(d.Summary.Total, "suppression"), count(d.Summary.Files, "file"))

	if d.Summary.WithoutReason > 0 {
		fmt.Fprintf(&b, ", %d without a reason", d.Summary.WithoutReason)
	}

	b.WriteByte('\n')

	_, err := io.WriteString(w, b.String())

	return err // @serenity-ignore no-unwrapped-errors: the caller says what failed
}

func count(n int, name string) string {
	if n == 1 {
		return "1 " + name
	}

	return fmt.Sprintf("%d %ss", n, name)
}
