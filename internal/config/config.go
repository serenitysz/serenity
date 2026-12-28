package config

import (
	"os"
	"path/filepath"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

// Read reads a config file, ready to use: with the rules of its preset. What the file leaves out
// has the value of Default. Everything wrong with the file comes in one error, whose
// exception.Problems have the positions.
func Read(path string) (*rules.Config, error) { return load(path, nil) }

// ReadLines is Read, and also returns where the keys are.
func ReadLines(path string) (*rules.Config, Lines, error) {
	lines := Lines{}
	cfg, err := load(path, lines)

	return cfg, lines, err
}

func load(path string, lines Lines) (*rules.Config, error) {
	if err := CheckFormat(path); err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, exception.ConfigError("could not read config file %q: %w", path, err)
	}

	return parse(path, data, lines)
}

// Parse is Read for a file that may not be there yet.
func Parse(path string, data []byte) (*rules.Config, error) { return parse(path, data, nil) }

func parse(path string, data []byte, lines Lines) (*rules.Config, error) {
	cfg := base()
	wd, _ := os.Getwd()

	if err := exception.ConfigProblems(decode(rules.RelPath(wd, path), data, cfg, lines)); err != nil {
		return nil, exception.WithHint(err, "every key and its values: "+version.DocsURL+"docs/configuration#reference")
	}

	if abs, err := filepath.Abs(path); err == nil {
		cfg.Root = filepath.Dir(abs)
	}

	return resolve(cfg), nil
}
