package migrate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/pelletier/go-toml/v2"
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/suggest"
)

// configNames returns the names that the config of a linter can have, or that of any of them with "".
func configNames(linter string) (names []string) {
	if linter != golangci {
		names = append(names, "revive.toml", ".revive.toml")
	}

	if linter != revive {
		names = append(names, ".golangci.yml", ".golangci.yaml", ".golangci.toml", ".golangci.json")
	}

	return names
}

// linterNamed returns the linter that an argument names, or "" for "".
func linterNamed(name string) (string, error) {
	switch strings.ToLower(name) {
	case "", revive:
		return strings.ToLower(name), nil
	case golangci, "golangci", "golangcilint":
		return golangci, nil
	default:
		return "", exception.WithHint(
			exception.CommandError("no migration from %q", name), suggest.Hint(name, revive, "golangci"),
		)
	}
}

// find returns the config of a linter, or of any of them with "", in this folder or in the closest
// one above it of the same repository. It returns "" when there is none.
func find(linter string) (string, error) {
	for dir := "."; ; dir = filepath.Join("..", dir) {
		var found []string

		for _, name := range configNames(linter) {
			if path := filepath.Join(dir, name); isFile(path) {
				found = append(found, path)
			}
		}

		switch {
		case len(found) == 1:
			return found[0], nil
		case len(found) > 1:
			return "", exception.WithHint(
				exception.CommandError("found more than one config: %s", strings.Join(found, ", ")),
				"say which one: serenity migrate --path "+render.Quote(found[0]),
			)
		}

		abs, err := filepath.Abs(dir)
		if _, git := os.Stat(filepath.Join(dir, ".git")); err != nil || git == nil || abs == filepath.Dir(abs) {
			return "", nil
		}
	}
}

func isFile(path string) bool {
	exists, err := config.Exists(path)
	return exists && err == nil
}

// read returns what a config file has, in the format that its extension says: TOML, or YAML, which
// has all of JSON.
func read(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, exception.CommandError("could not read %q: %w", path, errors.Unwrap(err))
	}

	data, tree := bytes.TrimPrefix(data, []byte("\ufeff")), map[string]any{}

	if strings.EqualFold(filepath.Ext(path), ".toml") {
		err = toml.Unmarshal(data, &tree)
	} else {
		err = yaml.Unmarshal(data, &tree)
	}

	if err != nil {
		return nil, exception.CommandError("%s%s", path, position(err))
	}

	return tree, nil
}

// position returns an error of a format as :line:column: message.
func position(err error) string {
	var (
		inTOML *toml.DecodeError
		inYAML yaml.Error
	)

	switch {
	case errors.As(err, &inTOML):
		line, column := inTOML.Position()
		return fmt.Sprintf(":%d:%d: %s", line, column, strings.TrimPrefix(inTOML.Error(), "toml: "))
	case errors.As(err, &inYAML) && inYAML.GetToken() != nil:
		at := inYAML.GetToken().Position
		return fmt.Sprintf(":%d:%d: %s", at.Line, at.Column, inYAML.GetMessage())
	default:
		return ": " + err.Error()
	}
}

// unread is what a note is about when a value of the config says nothing that can be used.
const unread = "config"

// decode puts a part of a config into v by its keys. A value of another type than the one that v has
// stays out.
func (p *plan) decode(part map[string]any, v any) error {
	data, err := json.Marshal(part)
	if err == nil {
		err = json.Unmarshal(data, v)
	}

	var wrong *json.UnmarshalTypeError
	if errors.As(err, &wrong) {
		// Before Go 1.27, a field without a tag has the name that it has in v.
		p.note(unread, "%s has the wrong type (%s), left out", strings.ToLower(wrong.Field), wrong.Value)

		return nil
	}

	return err // @serenity-ignore no-unwrapped-errors: the caller knows the file
}

// withoutDashes returns a map whose keys have no dashes. Revive takes any spelling of its keys.
func withoutDashes(tree map[string]any) map[string]any {
	plain := make(map[string]any, len(tree))
	for key, value := range tree {
		plain[strings.ReplaceAll(key, "-", "")] = value
	}

	return plain
}

// linterOf returns the linter that a config is for: the one named, or by the name of the file or by
// what it has.
func linterOf(name, path string, tree map[string]any) (string, error) {
	file := strings.ToLower(filepath.Base(path))

	switch {
	case name != "":
		return name, nil
	case strings.Contains(file, "golangci"):
		return golangci, nil
	case strings.Contains(file, revive):
		return revive, nil
	}

	for _, key := range []string{"linters", "linters-settings", "run", "formatters"} {
		if _, ok := tree[key]; ok {
			return golangci, nil
		}
	}

	if _, ok := tree["rule"]; ok {
		return revive, nil
	}

	if path == "" {
		return "", exception.WithHint(
			exception.CommandError("found no config of Revive or golangci-lint"),
			"name a file with --path, or start a new config with serenity init",
		)
	}

	return "", exception.WithHint(
		exception.CommandError("cannot tell which linter %s is for", path),
		"say it: serenity migrate revive --path "+render.Quote(path)+", or golangci",
	)
}
