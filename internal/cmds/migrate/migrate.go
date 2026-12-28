// Package migrate implements the serenity migrate command, which turns the config of another linter
// into one of Serenity.
package migrate

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/cmds/document"
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/suggest"
	"github.com/serenitysz/serenity/internal/version"
)

// Stdout is the output that prints the config instead of creating a file.
const Stdout = "-"

const configName = "serenity.json"

// Options are the flags of serenity migrate.
type Options struct {
	Linter                          string // revive, golangci-lint, or "" to take the one that there is
	Path, Output, Preset, Format    string
	Force, DryRun, Similar, Verbose bool
	// Comments replaces those that hide issues from the other linter.
	Comments bool
	// Again is this command as it was typed, for those that the report proposes.
	Again string
}

// Run creates a config that does what the one of another linter does, and writes a report of it to w.
// If the config goes to w, the report goes to stderr.
func Run(w, stderr io.Writer, opts Options) error {
	to, stdout := w, io.Discard

	if opts.Output == Stdout && opts.Format == document.Pretty {
		to, stdout = stderr, w
	}

	return document.Write(to, opts.Format, "", func() (document.Document, error) {
		r, err := newReport(&opts)
		if err != nil {
			return nil, err
		}

		var cfg *rules.Config
		if r.Config == nil {
			cfg, err = config.Read(r.Output)
		} else {
			cfg, err = r.create(stdout)
		}

		if err != nil {
			return nil, err
		}

		r.Comments, err = replaceComments(cfg, r.matches(), r.Linter, opts.Comments && !opts.DryRun)

		return r, err
	})
}

// create writes the config, and returns it as serenity check would read it.
func (r *report) create(stdout io.Writer) (*rules.Config, error) {
	data := r.Config.format()

	switch {
	case r.Output == Stdout:
		if _, err := stdout.Write(data); err != nil {
			return nil, exception.InternalError("could not write the config: %w", err)
		}
	case !r.opts.DryRun:
		if err := config.Create(r.Output, data, r.opts.Force); err != nil {
			return nil, err
		}

		r.Written = true
	}

	return config.Parse(filepath.Join(r.root, configName), data)
}

// newReport reads the config of the other linter and says what it comes to here.
func newReport(opts *Options) (*report, error) {
	if presets := append(rules.Presets(), config.NoPreset); !slices.Contains(presets, opts.Preset) {
		return nil, exception.WithHint(
			exception.CommandError("unknown preset %q", opts.Preset), suggest.Hint(opts.Preset, presets...),
		)
	}

	r := newEmptyReport(opts)

	inUse, err := r.locate()
	if err != nil || inUse && r.From == "" {
		return r, err // without its config, any rule of the other linter counts
	}

	tree := map[string]any{"version": "2"} // without a file, golangci-lint does what version 2 does

	if r.From != "" {
		if tree, err = read(r.From); err != nil {
			return nil, err
		}
	}

	if r.Linter, err = linterOf(r.Linter, r.From, tree); err != nil {
		return nil, err
	}

	p := &plan{similar: opts.Similar, off: map[string]bool{}}

	if r.Linter == revive {
		p.project = newProject(r.root, r.root)
		err = p.reviveFile(tree, r.From == "")
	} else {
		err = p.golangciFile(tree, r.From, r.root)
	}

	if err != nil {
		return nil, exception.CommandError("could not read %s: %w", r.From, err)
	}

	r.fill(p, opts.Preset)

	if inUse {
		r.Config = nil
		return r, nil
	}

	return r, r.check()
}

// locate finds the config of the other linter and where ours goes. It reports whether ours is there
// already, so that only the comments are left to migrate.
func (r *report) locate() (inUse bool, err error) {
	o := r.opts

	if r.Linter, err = linterNamed(o.Linter); err != nil {
		return false, err
	}

	if r.From == "" {
		if r.From, err = find(r.Linter); err != nil {
			return false, err
		}

		r.root = filepath.Dir(r.From)
	}

	switch r.Output {
	case "":
		r.Output = filepath.Join(r.root, configName)
	case Stdout:
		return false, nil
	default:
		r.root = filepath.Dir(r.Output)
	}

	if !o.Comments || o.Force || o.Similar || o.Preset != config.NoPreset {
		return false, nil
	}

	var current string

	switch {
	case o.Output != "":
		current = o.Output
	case r.From != "":
		current, err = config.InDir(r.root)
	default:
		current, err = config.SearchConfigPath()
	}

	if err != nil || !isFile(current) {
		return false, err
	}

	r.Output = current

	return true, nil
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

// moduleOf returns the path of the module that a folder is in, or "" when there is none.
func moduleOf(dir string) string {
	mod, _ := os.ReadFile(filepath.Join(up(dir, "go.mod"), "go.mod"))

	for line := range strings.Lines(string(mod)) {
		if words := strings.Fields(line); len(words) > 1 && words[0] == "module" {
			return strings.Trim(words[1], "\"`")
		}
	}

	return ""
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
