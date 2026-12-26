package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/version"
)

// The names a config file can have.
const (
	jsonName  = "serenity.json"
	jsoncName = "serenity.jsonc"
)

// removedNames are the names of the formats that Serenity used to read.
var removedNames = [...]string{"serenity.yaml", "serenity.yml", "serenity.toml"}

func Exists(path string) (bool, error) {
	info, err := os.Stat(path)

	if err == nil {
		return !info.IsDir(), nil
	}

	if os.IsNotExist(err) {
		return false, nil
	}

	return false, exception.InternalError("could not access %q: %w", path, err)
}

func SearchConfigPath() (string, error) {
	if path, err := getFromEnv(); err != nil {
		return "", err
	} else if path != "" {
		return path, nil
	}

	wd, err := os.Getwd()

	if err != nil {
		return "", exception.InternalError("could not determine the current working directory: %w", err)
	}

	return Scan(wd)
}

// Scan returns the config file of start or of its closest parent with one, or "".
func Scan(start string) (string, error) {
	for dir := start; ; {
		if path, err := InDir(dir); err != nil || path != "" {
			return path, err
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}

		dir = parent
	}
}

// InDir returns the config file of dir, or "". Two config files in one folder are an error, and
// so is one in a format that is no longer read: using or skipping either would be a guess.
func InDir(dir string) (string, error) {
	path := existing(dir, jsonName)

	if jsonc := existing(dir, jsoncName); jsonc != "" {
		if path != "" {
			return "", exception.WithHint(
				exception.ConfigError("found both %q and %q", path, jsonc),
				"keep one of them: both can have comments and trailing commas",
			)
		}

		path = jsonc
	}

	for _, name := range removedNames {
		if removed := existing(dir, name); removed != "" {
			return "", removedFormatError(removed)
		}
	}

	return path, nil
}

// IsConfigFile reports whether path is an existing file with the name of a config, in a format
// that Serenity reads or used to read.
func IsConfigFile(path string) bool {
	name := filepath.Base(path)
	if name != jsonName && name != jsoncName && !slices.Contains(removedNames[:], name) {
		return false
	}

	return existing(filepath.Dir(path), name) != ""
}

// existing returns the path of the file name in dir, or "" when there is no such file.
func existing(dir, name string) string {
	path := filepath.Join(dir, name)
	if ok, err := Exists(path); err != nil || !ok {
		return ""
	}

	return path
}

// CheckFormat returns an error unless the extension of path is one of a config file.
func CheckFormat(path string) error {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".json", ".jsonc":
		return nil
	case ".yaml", ".yml", ".toml":
		return removedFormatError(path)
	default:
		return exception.WithHint(
			exception.ConfigError("config file %q is not a .json or .jsonc file", path),
			"use "+jsonName+" or "+jsoncName,
		)
	}
}

func removedFormatError(path string) error {
	return exception.WithHint(
		exception.ConfigError("config file %q is not JSON, the only format Serenity reads", path),
		"convert it to "+jsonName+", which can have comments; its schema is "+version.DocsURL+"schema.json",
	)
}

// Preset is a set of rules that init can write.
type Preset uint8

const (
	Recommended Preset = iota
	Strict
)

// Create writes a config file with a preset. autofix makes every check apply safe fixes.
func Create(path string, preset Preset, autofix bool) error {
	if err := CheckFormat(path); err != nil {
		return err // @serenity-ignore error-not-wrapped: already a CLI error, with its kind and context
	}

	if err := os.WriteFile(path, []byte(preset.file(autofix)), 0o644); err != nil {
		return exception.InternalError("could not write config file %q: %w", path, err)
	}

	return nil
}

// file returns the config file of the preset.
func (p Preset) file(autofix bool) string {
	text, assistance := recommendedFile, ""
	if p == Strict {
		text = strictFile
	}

	if autofix {
		assistance = autofixOn
	}

	return strings.Replace(text, autofixMark, assistance, 1)
}

func getFromEnv() (string, error) {
	env := os.Getenv("SERENITY_CONFIG_PATH")

	if env == "" {
		return "", nil
	}

	if ok, err := Exists(env); err != nil {
		return "", err
	} else if !ok {
		return "", exception.ConfigError("SERENITY_CONFIG_PATH points to %q, but the file does not exist", env)
	}

	return env, nil
}
