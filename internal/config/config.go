package config

import (
	"errors"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

// Read reads a config file, ready to use: on top of the files that it extends, and of the rules of its preset.
// What they leave out has the value of Default. Everything wrong with them comes in one error, whose
// exception.Problems have the positions.
func Read(path string) (*rules.Config, error) { return NewReader().Read(path) }

// ReadLines is Read, and also returns where the keys are.
func ReadLines(path string) (*rules.Config, Lines, error) {
	data, err := readText(path)
	if err != nil {
		return nil, nil, err
	}

	r, lines := NewReader(), Lines{}
	r.lines = true
	cfg, err := r.layers(path, data).config(lines)

	return cfg, lines, err
}

// Parse is Read for a file that may not be there yet.
func Parse(path string, data []byte) (*rules.Config, error) {
	return NewReader().layers(path, data).config(nil)
}

// Files returns the paths of a config file and of those that it extends, as far as they can be read.
func Files(path string) (all []string) {
	data, err := readfile.File(path)
	if err != nil {
		return nil
	}

	for _, layer := range NewReader().layers(path, data).files() {
		all = append(all, layer.file)
	}

	return all
}

// Read is the function Read for one of the configs of a run, given by its absolute path. One that says nothing but
// what it extends is that config itself.
func (r *Reader) Read(path string) (*rules.Config, error) {
	if l := r.defaults.over[path]; l != nil {
		return l.finish()
	}

	data, err := readText(path)
	if err != nil {
		return nil, err
	}

	return r.layers(path, data).finish()
}

// finish returns the config that the file is, the same one each time.
func (l *layer) finish() (cfg *rules.Config, err error) {
	if l.final != nil {
		return l.final, nil
	}

	if l.alone && l.problems == nil {
		// The patterns say the same here when every file of that config is on the way down to it, and it to this one.
		_, below := wayDown(l.under.dir, l.dir)
		if cfg, err = l.under.finish(); err == nil && below && !l.under.hasApart {
			l.final = cfg
			return cfg, nil
		}
	}

	l.final, err = l.config(nil)

	return l.final, err
}

func readText(path string) ([]byte, error) {
	if err := CheckFormat(path); err != nil {
		return nil, err
	}

	data, err := readfile.File(path)
	if err != nil {
		return nil, exception.ConfigError("could not read config file %q: %w", path, errors.Unwrap(err))
	}

	return data, nil
}

// configError returns the error of a config with these problems, or nil without any.
func configError(problems []exception.Problem) error {
	return exception.WithHint(
		exception.ConfigProblems(problems), "every key and its values: "+version.DocsURL+"docs/configuration#reference",
	)
}
