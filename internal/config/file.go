package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
)

// The names a config file can have.
const (
	jsonName  = "serenity.json"
	jsoncName = "serenity.jsonc"
)

// newFile is a config file but its schema and what follows it.
const newFile = `{
	"$schema": %q,
	%s
}
`

// New returns a config file with a preset, and the schema of this Serenity.
func New(preset string) []byte {
	return fmt.Appendf(nil, newFile, version.SchemaURL(version.Published()), fmt.Sprintf(`"linter": {
		"preset": %q
	}`, preset))
}

// NewOnTop is New for a config that extends another one, given by its path from there.
func NewOnTop(base string) []byte {
	name, _ := json.Marshal(base) // a string always can be
	return fmt.Appendf(nil, newFile, version.SchemaURL(version.Published()), `"extends": `+string(name))
}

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

	return false, exception.CommandError("could not access %q: %w", path, errors.Unwrap(err))
}

func SearchConfigPath() (string, error) {
	if path, err := getFromEnv(); err != nil {
		return "", err
	} else if path != "" {
		return path, nil
	}

	wd, err := os.Getwd()

	if err != nil {
		return "", exception.CommandError("could not determine the current working directory: %w", err)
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

// Above returns the config file that a new one in a folder goes on top of, or "": that of the closest folder
// around it in the same repository. Others who have the code do not have one outside.
func Above(folder string) (string, error) {
	for {
		_, err := os.Lstat(filepath.Join(folder, ".git"))

		parent := filepath.Dir(folder)
		if err == nil || parent == folder {
			return "", nil
		}

		if path, err := InDir(parent); err != nil || path != "" {
			return path, err
		}

		folder = parent
	}
}

// MayBeNamed reports whether InDir looks for a file with a name like this one. Some systems do not tell capital
// letters.
func MayBeNamed(name string) bool {
	const start = "serenity."
	return len(name) > len(start) && strings.EqualFold(name[:len(start)], start)
}

// InDir returns the config file of dir, or "". Two config files in one folder are an error, and
// so is one in a format that is no longer read: using or skipping either would be a guess. The path is
// then the one of the file that is wrong.
func InDir(dir string) (string, error) {
	path := existing(dir, jsonName)

	if jsonc := existing(dir, jsoncName); jsonc != "" {
		if path != "" {
			return jsonc, exception.WithHint(
				exception.ConfigError("found both %q and %q", path, jsonc),
				"keep one of them: both can have comments and trailing commas",
			)
		}

		path = jsonc
	}

	for _, name := range removedNames {
		if removed := existing(dir, name); removed != "" {
			return removed, removedFormatError(removed)
		}
	}

	return path, nil
}

// Among is InDir for a folder whose files that MayBeNamed reports are known. One with the right name is the config
// without another look at the disk.
func Among(dir string, files []os.DirEntry) (string, error) {
	if len(files) == 1 && files[0].Type().IsRegular() {
		if name := files[0].Name(); name == jsonName || name == jsoncName {
			return filepath.Join(dir, name), nil
		}
	}

	return InDir(dir)
}

// otherInDir returns the config file in the folder of path that a second one, at path, would leave
// Serenity with two of, or "". One with a name of its own is only read by --config, so it can stay
// next to any.
func otherInDir(path string) (string, error) {
	name := filepath.Base(path)
	if name != jsonName && name != jsoncName {
		return "", nil
	}

	existing, err := InDir(filepath.Dir(path))
	if filepath.Base(existing) == name {
		existing = ""
	}

	return existing, err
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

// Flag returns the flag that a command needs to use the config at path, or "" when a search from this
// folder finds it.
func Flag(path string) string {
	found, err := SearchConfigPath()
	if abs, absErr := filepath.Abs(path); err == nil && absErr == nil && found == abs {
		return ""
	}

	return " -c " + render.Quote(path)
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
		"convert it to "+jsonName+", which can have comments; its schema is "+version.SchemaURL(version.Published()),
	)
}

// Create writes a new config file. It takes the place of the one at path only with force.
func Create(path string, data []byte, force bool) error {
	if err := CheckFormat(path); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	if exists, err := Exists(path); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	} else if exists && !force {
		return exception.WithHint(exception.CommandError("%s already exists", path), "add --force to overwrite it")
	}

	if other, err := otherInDir(path); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	} else if other != "" {
		return exception.WithHint(
			exception.CommandError("there is already a config, %s, and a folder can only have one", other), "delete it first",
		)
	}

	if err := os.WriteFile(path, data, 0o644); errors.Is(err, fs.ErrNotExist) {
		return exception.CommandError("the folder %q does not exist", filepath.Dir(path))
	} else if err != nil {
		return exception.CommandError("could not write config file %q: %w", path, errors.Unwrap(err))
	}

	return nil
}

// SchemaNotice says which line of the config at path names the schema of another version than
// wanted, and what to put there. It is "" when none does.
func SchemaNotice(path, wanted string) string {
	data, err := os.ReadFile(path)
	if err != nil || wanted == "" {
		return ""
	}

	blankComments(data)

	key := regexp.MustCompile(`"\$schema"\s*:\s*"` + regexp.QuoteMeta(version.DocsURL) + `v([^/"]+)/schema\.json"`)

	found := key.FindSubmatch(data)
	if found == nil || string(found[1]) == wanted {
		return ""
	}

	before, _, _ := bytes.Cut(data, found[0])

	return fmt.Sprintf("The $schema of %s is for Serenity %s. Change line %d to:\n\n  \"$schema\": %q,\n",
		filepath.Base(path), found[1], bytes.Count(before, []byte("\n"))+1, version.SchemaURL(wanted))
}

// pathEnv is the variable with the path of a config, which is then the one for all the code.
const pathEnv = "SERENITY_CONFIG_PATH"

// IsInEnv reports whether the environment has the path of the config to use.
func IsInEnv() bool { return os.Getenv(pathEnv) != "" }

func getFromEnv() (string, error) {
	env := os.Getenv(pathEnv)

	if env == "" {
		return "", nil
	}

	if ok, err := Exists(env); err != nil {
		return "", err
	} else if !ok {
		problem := "the file does not exist"
		if IsFolder(env) {
			problem = "that is a folder"
		}

		return "", exception.WithHint(
			exception.ConfigError(pathEnv+" points to %q, but %s", env, problem),
			"set it to a config file, or unset it to use the closest "+jsonName,
		)
	}

	return env, nil
}

// IsFolder reports whether there is a folder at path, where a person says that a config file is.
func IsFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
