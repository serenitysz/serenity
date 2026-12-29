// Package config implements the serenity config command.
package config

import (
	"cmp"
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

// folder returns the one of the config file, and whether the current folder is in it.
func (a *answer) folder() (folder string, around bool) {
	path, _ := filepath.Abs(a.path)
	folder = filepath.Dir(path)

	wd, _ := os.Getwd()
	rel, err := filepath.Rel(folder, wd)

	return folder, err == nil && filepath.IsLocal(rel)
}

// Run writes the config that applies to a project to w, or to one file of it unless file is "".
func Run(w io.Writer, file string, opts Options) error {
	return document.Write(w, opts.Format, "\t", func() (document.Document, error) {
		var a *answer

		path, err := check.FindConfig(opts.ConfigPath)
		if err != nil {
			return nil, err
		}

		if file == "" {
			a, err = load(path)
		} else {
			a, err = loadFor(file, path, opts)
		}

		if err != nil {
			return nil, err
		}

		// A config that -c takes from elsewhere is not about the code in its folder.
		folder, around := a.folder()
		if opts.Format == document.JSON && (around || a.settings.Config != "") {
			a.Config = config.For(folder, *a.Config)
		}

		return a, nil
	})
}

// load returns the config at path, or the default one for "".
func load(path string) (*answer, error) {
	if path == "" {
		return &answer{Config: config.Default()}, nil
	}

	cfg, lines, err := config.ReadLines(path)
	if err != nil {
		return nil, err
	}

	return &answer{Config: cfg, path: path, lines: lines}, nil
}

// loadFor returns the config that applies to a file, with only what does. path is the one of the current folder.
func loadFor(file, path string, opts Options) (*answer, error) {
	targets, err := check.ResolveTargets([]string{file})
	if err != nil {
		return nil, err
	}

	if info, err := os.Stat(targets[0]); err == nil && info.IsDir() {
		return nil, exception.WithHint(
			exception.CommandError("%q is a directory", file),
			"name a Go file, or none to see the config of the project",
		)
	}

	cfg, configs, err := check.LoadConfig(opts.ConfigPath)
	if err != nil {
		return nil, err
	}

	settings, err := linter.New(cfg, linter.Options{Configs: configs}).Settings(targets[0])
	if err != nil {
		return nil, err
	}

	a, err := load(cmp.Or(settings.Config, path))
	if err != nil {
		return nil, err
	}

	a.file, a.settings = relative(targets[0]), settings
	a.Linter.Rules, a.Linter.Overrides = settings.Rules, nil
	a.Linter.Off = settings.SkippedBy != ""

	return a, nil
}

func relative(path string) string {
	wd, _ := os.Getwd()
	return rules.RelPath(wd, path)
}
