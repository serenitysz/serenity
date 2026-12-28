// Package cache implements the serenity cache commands.
package cache

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/serenitysz/serenity/internal/cmds/document"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
)

// schemaVersion changes when a field of the JSON documents is renamed or removed.
const schemaVersion = 1

// CleanOptions are the flags of serenity cache clean.
type CleanOptions struct {
	Format   string
	Projects []string
	DryRun   bool
	// Again is this command as it was typed, for the one that a dry run proposes.
	Again string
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

	again string
}

// Dir writes the cache directory. It does not have to exist, or to be one.
func Dir(w io.Writer) error {
	dir, err := findDir()
	if err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	if _, err := fmt.Fprintln(w, dir); err != nil {
		return exception.InternalError("could not write the output: %w", err)
	}

	return nil
}

// Info writes how much the cache holds.
func Info(w io.Writer, format string) error {
	return document.Write(w, format, "", func() (document.Document, error) {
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
	return document.Write(w, opts.Format, "", func() (document.Document, error) {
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
			Bytes: removed.Bytes, Packages: removed.Packages, NotCached: removed.NotCached, again: opts.Again,
		}
		if doc.NotCached == nil {
			doc.NotCached = []string{} // [] in the document, not null
		}

		return doc, nil
	})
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

func (d *infoDocument) Print(s render.Screen) {
	const minute = "2006-01-02 15:04"

	s.Title("cache")
	fmt.Fprintln(s)
	s.Detail("folder", d.Dir, "", "")

	if d.Bytes == 0 {
		s.Detail("size", "empty", "", "")
		return
	}

	s.Detail("size", formatSize(d.Bytes), "", " • "+count(d.Packages, "package")+" in "+count(d.Indexes, "index file"))

	if d.Oldest != nil {
		s.Detail("written", d.Oldest.Local().Format(minute), "", " • the oldest index file")
		s.Detail("", d.Newest.Local().Format(minute), "", " • the newest one")
	}

	if d.Outdated.Files > 0 {
		s.Detail("unused", formatSize(d.Outdated.Bytes), "", " • "+count(d.Outdated.Files, "file")+" of other versions")
	}

	fmt.Fprintln(s)
	s.Command("clean", "serenity cache clean")
}

func (d *cleanDocument) Print(s render.Screen) {
	what := count(d.Packages, "package") + " (" + formatSize(d.Bytes) + ")"
	if d.Packages == 0 {
		what = formatSize(d.Bytes) + " of unused files"
	}

	switch {
	case d.Bytes == 0 && len(d.NotCached) == 0:
		s.Info("the cache is empty")
	case d.Bytes == 0:
	case d.DryRun:
		s.Info("would remove %s", what)
	default:
		s.Done("removed %s", what)
	}

	for _, path := range d.NotCached {
		s.Info("nothing cached for %s", path)
	}

	fmt.Fprintln(s)
	s.Detail("folder", d.Dir, "", "")

	if d.DryRun && d.Bytes > 0 {
		s.Command("clean", strings.Replace(d.again, " --dry-run", "", 1))
	}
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
