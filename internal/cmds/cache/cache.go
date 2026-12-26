// Package cache implements the serenity cache commands.
package cache

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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

// Dir writes the cache directory.
func Dir(w io.Writer) error {
	dir, err := cacheDir()
	if err != nil {
		return err // @serenity-ignore error-not-wrapped: already a CLI error, with its kind and context
	}

	return write(w, dir+"\n")
}

// Info writes how much the cache holds.
func Info(w io.Writer, format string) error {
	return run(w, format, func() (string, any, error) {
		dir, err := cacheDir()
		if err != nil {
			return "", nil, err
		}

		info, err := linter.ReadCacheInfo(dir)
		if err != nil {
			return "", nil, exception.InternalError("could not read the cache: %w", err)
		}

		return infoText(dir, info), newInfoDocument(dir, info), nil
	})
}

// Clean removes the packages at or below paths from the cache, or everything without paths.
func Clean(w io.Writer, paths []string, opts CleanOptions) error {
	return run(w, opts.Format, func() (string, any, error) {
		dir, err := cacheDir()
		if err != nil {
			return "", nil, err
		}

		targets, err := resolveTargets(slices.Concat(paths, opts.Projects))
		if err != nil {
			return "", nil, err
		}

		removed, err := linter.CleanCache(dir, targets, opts.DryRun)
		if err != nil {
			return "", nil, exception.InternalError("could not clean the cache: %w", err)
		}

		doc := cleanDocument{
			Version: schemaVersion, Serenity: version.Version, Dir: dir, DryRun: opts.DryRun,
			Bytes: removed.Bytes, Packages: removed.Packages,
			NotCached: append([]string{}, removed.NotCached...), // [] in the document, not null
		}

		return cleanText(dir, removed, opts.DryRun), doc, nil
	})
}

// run writes what a command returns in the format asked for. In JSON, an error leaves a
// document too, as in serenity check.
func run(w io.Writer, format string, command func() (text string, doc any, err error)) error {
	if format != formatPretty && format != formatJSON {
		return exception.WithHint(exception.CommandError("unknown output format %q", format), "use pretty or json")
	}

	text, doc, err := command()

	if format == formatPretty {
		if err != nil {
			return err // @serenity-ignore error-not-wrapped: already a CLI error, with its kind and context
		}

		return write(w, text)
	}

	if err != nil {
		_ = check.WriteJSONError(w, err)
		return err // @serenity-ignore error-not-wrapped: already a CLI error, with its kind and context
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

func cacheDir() (string, error) {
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

		targets = append(targets, abs)
	}

	return targets, nil
}

func newInfoDocument(dir string, info linter.CacheInfo) infoDocument {
	doc := infoDocument{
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

func infoText(dir string, info linter.CacheInfo) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Directory:  %s\n", dir)
	fmt.Fprintf(&b, "Size:       %s\n", formatSize(info.Bytes))
	fmt.Fprintf(&b, "Indexes:    %d (one per project and config)\n", info.Indexes)
	fmt.Fprintf(&b, "Packages:   %d\n", info.Packages)

	if info.Indexes > 0 {
		fmt.Fprintf(&b, "Oldest:     %s\n", info.Oldest.Local().Format("2006-01-02 15:04"))
		fmt.Fprintf(&b, "Newest:     %s\n", info.Newest.Local().Format("2006-01-02 15:04"))
	}

	if info.OutdatedFiles > 0 {
		fmt.Fprintf(&b, "Outdated:   %s, %s (serenity cache clean removes them)\n",
			count(info.OutdatedFiles, "file"), formatSize(info.OutdatedBytes))
	}

	return b.String()
}

func cleanText(dir string, removed linter.CacheRemoval, dryRun bool) string {
	var b strings.Builder

	verb := "Removed"
	if dryRun {
		verb = "Would remove"
	}

	switch {
	case removed.Packages == 0 && removed.Bytes > 0:
		fmt.Fprintf(&b, "%s %s of outdated files from %s\n", verb, formatSize(removed.Bytes), dir)
	case removed.Packages > 0:
		fmt.Fprintf(&b, "%s %s (%s) from %s\n", verb, count(removed.Packages, "package"), formatSize(removed.Bytes), dir)
	case len(removed.NotCached) == 0:
		fmt.Fprintf(&b, "The cache is empty: %s\n", dir)
	}

	for _, path := range removed.NotCached {
		fmt.Fprintf(&b, "Nothing cached for %s\n", path)
	}

	return b.String()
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
