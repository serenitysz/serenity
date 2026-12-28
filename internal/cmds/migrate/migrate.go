// Package migrate implements the serenity migrate command, which turns the config of another linter
// into one of Serenity.
package migrate

import (
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/serenitysz/serenity/internal/cmds/document"
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/suggest"
	"github.com/serenitysz/serenity/internal/version"
)

// Stdout is the output that prints the config instead of creating a file.
const Stdout = "-"

// Options are the flags of serenity migrate.
type Options struct {
	Linter                          string // revive, golangci-lint, or "" to take the one that there is
	Path, Output, Preset, Format    string
	Force, DryRun, Similar, Verbose bool
	// Again is this command as it was typed, for those that the report proposes.
	Again string
}

// Run creates a config that does what the one of another linter does, and writes a report of it to w.
// If the config goes to w, the report goes to stderr.
func Run(w, stderr io.Writer, opts Options) error {
	to := w

	printed := opts.Output == Stdout && opts.Format == document.Pretty
	if printed {
		to = stderr
	}

	return document.Write(to, opts.Format, "", func() (document.Document, error) {
		r, err := newReport(&opts)
		if err != nil {
			return nil, err
		}

		data := r.Config.format()

		switch {
		case printed:
			if _, err = w.Write(data); err != nil {
				err = exception.InternalError("could not write the config: %w", err)
			}
		case !opts.DryRun && opts.Output != Stdout:
			err = config.Create(r.Output, data, opts.Force)
			r.Written = err == nil
		}

		return r, err
	})
}

// newReport reads the config of the other linter and says what it comes to here.
func newReport(opts *Options) (*report, error) {
	if presets := []string{"none", config.Recommended, config.Strict}; !slices.Contains(presets, opts.Preset) {
		return nil, exception.WithHint(
			exception.CommandError("unknown preset %q", opts.Preset), suggest.Hint(opts.Preset, presets...),
		)
	}

	name, err := linterNamed(opts.Linter)
	if err != nil {
		return nil, err
	}

	r := &report{Version: schemaVersion, Serenity: version.Version, From: opts.Path, Output: opts.Output, opts: opts}
	root := "."

	if r.From == "" {
		if r.From, err = find(name); err != nil {
			return nil, err
		}

		root = filepath.Dir(r.From)
	}

	switch r.Output {
	case "":
		r.Output = filepath.Join(root, "serenity.json")
	case Stdout:
	default:
		root = filepath.Dir(r.Output)
	}

	tree := map[string]any{"version": "2"} // without a file, golangci-lint does what version 2 does

	if r.From != "" {
		if tree, err = read(r.From); err != nil {
			return nil, err
		}
	}

	if r.Linter, err = linterOf(name, r.From, tree); err != nil {
		return nil, err
	}

	p := &plan{similar: opts.Similar, off: map[string]bool{}}

	if r.Linter == revive {
		p.project = newProject(root, root)
		err = p.reviveFile(tree, r.From == "")
	} else {
		err = p.golangciFile(tree, r.From, root)
	}

	if err != nil {
		return nil, exception.CommandError("could not read %s: %w", r.From, err)
	}

	r.fill(p, opts.Preset)

	return r, r.check()
}

// newConfig is the config to create. It has no more than what the other one says.
type newConfig struct {
	Schema string             `json:"$schema"`
	Linter rules.LinterConfig `json:"linter"`
	Files  rules.FilesConfig  `json:"files,omitzero"`
	Issues issues             `json:"issues,omitzero"`
}

// config returns the config for what was added to the plan.
func (p *plan) config(preset string) newConfig {
	for _, f := range p.exclude {
		if p.place(f) {
			p.files.Exclude = append(p.files.Exclude, f.globs...)
		}
	}

	p.files.Exclude = needed(p.files.Exclude)
	schema, linter := version.SchemaURL(version.Published()), p.linterConfig(preset)

	return newConfig{schema, linter, p.files, p.issues}
}

// up returns the closest folder with a file or folder of this name, from dir up, or dir when there is
// none.
func up(dir, name string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}

	for at := abs; ; at = filepath.Dir(at) {
		if _, err := os.Stat(filepath.Join(at, name)); err == nil {
			return at
		}

		if at == filepath.Dir(at) {
			return dir
		}
	}
}
