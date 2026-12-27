// Package cache implements the serenity cache commands.
package cache

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/serenitysz/serenity/internal/cmds/check"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/version"
)

// schemaVersion changes when a field of the JSON documents is renamed or removed.
const schemaVersion = 1

const (
	formatPretty = "pretty"
	formatJSON   = "json"
)

// CleanOptions are the flags of serenity cache clean.
type CleanOptions struct {
	Format   string
	Projects []string
	DryRun   bool
}

type infoDocument struct {
	Version  int              `json:"version"`
	Serenity string           `json:"serenity"`
	Dir      string           `json:"dir"`
	Bytes    int64            `json:"bytes"`
	Indexes  int              `json:"indexes"`
	Packages int              `json:"packages"`
	Oldest   *time.Time       `json:"oldest"`
	Newest   *time.Time       `json:"newest"`
	Outdated outdatedDocument `json:"outdated"`
}

type outdatedDocument struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

type cleanDocument struct {
	Version   int      `json:"version"`
	Serenity  string   `json:"serenity"`
	Dir       string   `json:"dir"`
	DryRun    bool     `json:"dryRun"`
	Bytes     int64    `json:"bytes"`
	Packages  int      `json:"packages"`
	NotCached []string `json:"notCached"`
}

// Dir writes the cache directory. It does not have to exist, or to be one.
func Dir(w io.Writer) error {
	dir, err := findDir()
	if err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	return write(w, dir+"\n")
}

// Info writes how much the cache holds.
func Info(w io.Writer, format string) error {
	return run(w, format, func() (document, error) {
		dir, err := cacheDir()
		if err != nil {
			return nil, err
		}

		info, err := linter.ReadCacheInfo(dir)
		if err != nil {
			return nil, exception.InternalError("could not read the cache: %w", err)
		}

		return newInfoDocument(dir, info), nil
	})
}

// Clean removes the packages at or below paths from the cache, or everything without paths.
func Clean(w io.Writer, paths []string, opts CleanOptions) error {
	return run(w, opts.Format, func() (document, error) {
		dir, err := cacheDir()
		if err != nil {
			return nil, err
		}

		targets, err := resolveTargets(slices.Concat(paths, opts.Projects))
		if err != nil {
			return nil, err
		}

		removed, err := linter.CleanCache(dir, targets, opts.DryRun)
		if err != nil {
			return nil, exception.InternalError("could not clean the cache: %w", err)
		}

		doc := &cleanDocument{
			Version: schemaVersion, Serenity: version.Version, Dir: dir, DryRun: opts.DryRun,
			Bytes: removed.Bytes, Packages: removed.Packages, NotCached: removed.NotCached,
		}
		if doc.NotCached == nil {
			doc.NotCached = []string{} // [] in the document, not null
		}

		return doc, nil
	})
}

// document is what a command answers: its fields in JSON, or text.
type document interface{ text() string }

// run writes what a command returns in the format asked for. In JSON, an error leaves a
// document too, as in serenity check.
func run(w io.Writer, format string, command func() (document, error)) error {
	if format != formatPretty && format != formatJSON {
		return exception.WithHint(exception.CommandError("unknown output format %q", format), "use pretty or json")
	}

	doc, err := command()
	if err != nil {
		if format == formatJSON {
			_ = check.WriteJSONError(w, err)
		}

		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	if format == formatPretty {
		return write(w, doc.text())
	}

	data, err := json.Marshal(doc)
	if err != nil {
		return exception.InternalError("could not encode the output: %w", err)
	}

	return write(w, string(data)+"\n")
}

func write(w io.Writer, text string) error {
	if _, err := io.WriteString(w, text); err != nil {
		return exception.InternalError("could not write the output: %w", err)
	}

	return nil
}

// cacheDir returns the cache directory. It is an error if there is something else there.
func cacheDir() (string, error) {
	dir, err := findDir()
	if err != nil {
		return "", err
	}

	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		return "", exception.WithHint(
			exception.CommandError("the cache directory %q is a file", dir),
			"set SERENITY_CACHE_DIR to a directory",
		)
	}

	return dir, nil
}

func findDir() (string, error) {
	dir, err := linter.CacheDir()
	if err != nil {
		return "", exception.WithHint(
			exception.InternalError("could not find the cache directory: %w", err),
			"set SERENITY_CACHE_DIR to choose one",
		)
	}

	return dir, nil
}

// resolveTargets returns the absolute directories that args name. They may not exist: the cache
// can have packages of a project that is gone.
func resolveTargets(args []string) ([]string, error) {
	targets := make([]string, 0, len(args))

	for _, arg := range args {
		if arg == "" {
			// Usually a shell variable that is not set. The working directory would be a guess.
			return nil, exception.WithHint(exception.CommandError("empty path"), "pass a directory, or . for this one")
		}

		dir := arg
		if base := filepath.Base(arg); base == "..." {
			dir = filepath.Dir(arg)
		}

		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, exception.InternalError("could not resolve %q: %w", arg, err)
		}

		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
			return nil, exception.WithHint(
				exception.CommandError("%q is not a directory", arg),
				"the cache is kept by package: pass the directory of the file",
			)
		}

		if !slices.Contains(targets, abs) {
			targets = append(targets, abs)
		}
	}

	return targets, nil
}

func newInfoDocument(dir string, info linter.CacheInfo) *infoDocument {
	doc := &infoDocument{
		Version: schemaVersion, Serenity: version.Version, Dir: dir,
		Bytes: info.Bytes, Indexes: info.Indexes, Packages: info.Packages,
		Outdated: outdatedDocument{Files: info.OutdatedFiles, Bytes: info.OutdatedBytes},
	}

	if info.Indexes > 0 {
		oldest, newest := info.Oldest.UTC(), info.Newest.UTC()
		doc.Oldest, doc.Newest = &oldest, &newest
	}

	return doc
}

func (d *infoDocument) text() string {
	const minute = "2006-01-02 15:04"

	text := "Directory:  " + d.Dir +
		"\nSize:       " + formatSize(d.Bytes) +
		"\nIndexes:    " + strconv.Itoa(d.Indexes) + " (one per project and config)" +
		"\nPackages:   " + strconv.Itoa(d.Packages) + "\n"

	if d.Oldest != nil {
		text += "Oldest:     " + d.Oldest.Local().Format(minute) +
			"\nNewest:     " + d.Newest.Local().Format(minute) + "\n"
	}

	if d.Outdated.Files > 0 {
		text += "Outdated:   " + count(d.Outdated.Files, "file") + ", " + formatSize(d.Outdated.Bytes) +
			" (serenity cache clean removes them)\n"
	}

	return text
}

func (d *cleanDocument) text() string {
	verb := "Removed "
	if d.DryRun {
		verb = "Would remove "
	}

	text := ""

	switch {
	case d.Packages > 0:
		text = verb + count(d.Packages, "package") + " (" + formatSize(d.Bytes) + ") from " + d.Dir + "\n"
	case d.Bytes > 0:
		text = verb + formatSize(d.Bytes) + " of outdated files from " + d.Dir + "\n"
	case len(d.NotCached) == 0:
		text = "The cache is empty: " + d.Dir + "\n"
	}

	for _, path := range d.NotCached {
		text += "Nothing cached for " + path + "\n"
	}

	return text
}

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(n) + " " + noun + "s"
}

// formatSize writes bytes with the largest unit that keeps the number at 1 or more.
func formatSize(bytes int64) string {
	const (
		step = 1000
		// roundsUp and above would be written as 1000.0.
		roundsUp = 999.95
	)

	if bytes < step {
		return strconv.FormatInt(bytes, 10) + " B"
	}

	size := float64(bytes) / step

	for _, unit := range [...]string{"kB", "MB"} {
		if size < roundsUp {
			return strconv.FormatFloat(size, 'f', 1, 64) + " " + unit
		}

		size /= step
	}

	return strconv.FormatFloat(size, 'f', 1, 64) + " GB"
}
