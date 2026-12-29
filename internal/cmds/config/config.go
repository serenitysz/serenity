// Package config implements the serenity config command.
package config

import (
	"io"
	"os"
	"path/filepath"

	"github.com/serenitysz/serenity/internal/cmds/check"
	"github.com/serenitysz/serenity/internal/cmds/document"
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/rules"
)

// Options are the flags of serenity config.
type Options struct {
	Format     string
	ConfigPath string
}

// answer is the config that applies. Its JSON is a config file that says the same.
type answer struct {
	*rules.Config

	path  string // of the config file, or "" without one
	lines config.Lines

	// file is the one that it applies to, or "" for the whole project, and settings is what a run
	// does with it.
	file     string
	settings linter.Settings
}

// folder returns the one of the config file.
func (a *answer) folder() string {
	path, _ := filepath.Abs(a.path)
	return filepath.Dir(path)
}

// Run writes the config that applies to a project to w, or to one file of it unless file is "".
func Run(w io.Writer, file string, opts Options) error {
	return document.Write(w, opts.Format, "\t", func() (document.Document, error) {
		a, err := load(opts.ConfigPath)
		if err != nil {
			return nil, err
		}

		if file != "" {
			err = a.narrow(file)
		}

		// A config that -c takes from elsewhere is not about the code in its folder.
		if folder := a.folder(); opts.Format == document.JSON && within(folder) {
			a.Config = config.For(folder, *a.Config)
		}

		return a, err
	})
}

// within reports whether the current folder is a folder or below it.
func within(folder string) bool {
	wd, _ := os.Getwd()
	rel, err := filepath.Rel(folder, wd)

	return err == nil && filepath.IsLocal(rel)
}

func load(path string) (*answer, error) {
	path, err := check.FindConfig(path)
	if err != nil {
		return nil, err
	}

	if path == "" {
		return &answer{Config: config.Default()}, nil
	}

	cfg, lines, err := config.ReadLines(path)
	if err != nil {
		return nil, err
	}

	return &answer{Config: cfg, path: path, lines: lines}, nil
}

// narrow leaves in the config what applies to one file.
func (a *answer) narrow(file string) error {
	targets, err := check.ResolveTargets([]string{file})
	if err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	if info, err := os.Stat(targets[0]); err == nil && info.IsDir() {
		return exception.WithHint(
			exception.CommandError("%q is a directory", file),
			"name a Go file, or none to see the config of the project",
		)
	}

	a.file = relative(targets[0])
	a.settings = linter.New(a.Config, linter.Options{MaxFileSize: a.Files.MaxSize}).Settings(targets[0])
	a.Linter.Rules, a.Linter.Overrides = a.settings.Rules, nil
	a.Linter.Off = a.settings.SkippedBy != ""

	return nil
}

func relative(path string) string {
	wd, _ := os.Getwd()
	return rules.RelPath(wd, path)
}
