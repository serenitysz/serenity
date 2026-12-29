// Package update replaces the running binary with another release, and tells of new ones.
package update

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"runtime"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
)

// tryAgain is what to do when the releases do not answer, or with something else.
const tryAgain = "try again, or download it from " + releasesURL

var stdout = render.Stdout

// Run puts a release, or the latest one with "", in the place of the running binary. With check it
// only tells whether there is a newer one. A binary that Homebrew or the go command installed is
// theirs to replace: the error has the command.
func Run(ctx context.Context, wanted string, check bool) error {
	exe, kind, err := findInstall()
	if err != nil {
		return exception.CommandError("could not find the running binary: %w", err)
	}

	if kind == fromSource {
		return refuseSource(check)
	}

	to, err := findTarget(ctx, wanted)
	if err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	if to == "" {
		tellSchema(version.Published())
		return nil
	}

	stdout.Title(stdout.Paint(version.Version, render.Gray), "→", stdout.Paint(to, render.Green))

	if kind == fromRelease && !check {
		return installRelease(ctx, exe, to)
	}

	describe(ctx, stdout, to)

	if check {
		fmt.Fprintf(stdout, "Run %s to install it.\n", stdout.Paint(kind.command(""), render.Bold))
		return nil
	}

	return managedError(kind, wanted, to)
}

// refuseSource tells how to get a release in the place of a binary built from source. That is an
// error for an update, and the answer of a check.
func refuseSource(check bool) error {
	s := render.Stderr
	if check {
		s = stdout
	}

	s.Title("• " + version.BuiltAt())
	fmt.Fprintln(s)

	if check {
		fromSourceError.WriteCLI(stdout, false)
		return nil
	}

	return fromSourceError
}

// findTarget returns the version to install: wanted, or the latest one with "". When there is
// nothing to install it returns "", and says why.
func findTarget(ctx context.Context, wanted string) (string, error) {
	if wanted != "" {
		to, ok := parseVersion(wanted)
		if !ok {
			return "", exception.WithHint(exception.CommandError("%q is not a version", wanted), "write one such as v0.3.1")
		}

		if to == version.Version {
			stdout.Done("Serenity %s is already installed", to)
			return "", nil
		}

		return to, nil
	}

	latest, err := latestRelease(ctx)

	switch {
	case err != nil:
		return "", exception.WithHint(exception.CommandError("could not look for a new version: %w", err), tryAgain)
	case latest == "":
		stdout.Title(stdout.Paint(version.Version, render.Gray), "• no version has been released yet")
		return "", nil
	case !isNewer(latest):
		stdout.Done("Serenity %s is up to date", version.Version)
		return "", nil
	}

	return latest, nil
}

func isNewer(v string) bool { return compareVersions(v, version.Version) > 0 }

func installRelease(ctx context.Context, exe, to string) error {
	data, err := download(ctx, to)
	if errors.Is(err, errNotFound) {
		return exception.WithHint(
			exception.CommandError("there is no Serenity %s for %s/%s", to, runtime.GOOS, runtime.GOARCH),
			"the versions are in "+releasesURL,
		)
	}

	if err != nil {
		return exception.WithHint(exception.CommandError("could not download Serenity %s: %w", to, err), tryAgain)
	}

	describe(ctx, stdout, to)
	stdout.Done("the archive has the checksum of the release")

	if err := replace(exe, data); err != nil {
		err = exception.CommandError("could not replace %s: %w", exe, err)
		if errors.Is(err, fs.ErrPermission) {
			err = exception.WithHint(err, "run it as a user that can write there")
		}

		return err // @serenity-ignore no-unwrapped-errors: wrapped above
	}

	stdout.Done("replaced %s", exe)
	tellSchema(to)

	return nil
}

// tellSchema prints what to change in the config of this directory, if it names the schema of
// another version.
func tellSchema(to string) {
	path, _ := config.SearchConfigPath()
	if notice := config.SchemaNotice(path, to); notice != "" {
		fmt.Fprint(stdout, "\n"+notice)
	}
}
