// Package update replaces the running binary with another release, and tells of new ones.
package update

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"runtime"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
)

// Run puts a release, or the latest one with "", in the place of the running binary. With check it
// only tells whether there is a newer one. A binary that Homebrew or the go command installed is
// theirs to replace: the error has the command.
func Run(ctx context.Context, wanted string, check bool) error {
	exe, kind, err := findInstall()
	if err != nil {
		return exception.InternalError("could not find the running binary: %w", err)
	}

	if kind == fromSource {
		return exception.WithHint(
			exception.CommandError("this Serenity was built from source, so it has no version to update"),
			"run "+fromGoInstall.command("")+", or download a release from "+releasesURL,
		)
	}

	to, err := findTarget(ctx, wanted)

	if err != nil || to == "" {
		return err // @serenity-ignore error-not-wrapped: already a CLI error, with its kind and context
	}

	fmt.Println(paint("Serenity", render.Bold), paint(version.Version, render.Gray), "→", paint(to, render.Green))

	if kind == fromRelease && !check {
		return installRelease(ctx, exe, to)
	}

	describe(ctx, to)

	if check {
		fmt.Printf("Run %s to install it.\n", paint(kind.command(""), render.Bold))
		return nil
	}

	return managedError(kind, wanted, to)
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
			done("Serenity %s is already installed", to)
			return "", nil
		}

		return to, nil
	}

	latest, err := latestRelease(ctx)

	switch {
	case err != nil:
		return "", exception.InternalError("could not look for a new version: %w", err)
	case latest == "":
		fmt.Println("No version of Serenity has been released yet.")
		return "", nil
	case !isNewer(latest):
		done("Serenity %s is up to date", version.Version)
		return "", nil
	}

	return latest, nil
}

func isNewer(v string) bool { return compareVersions(v, version.Version) > 0 }

func managedError(kind installKind, wanted, to string) error {
	if kind == fromHomebrew && wanted != "" {
		return exception.WithHint(
			exception.CommandError("Homebrew installed this Serenity, and it only has the latest version"),
			"download "+to+" from "+releasesURL,
		)
	}

	if wanted == "" {
		to = ""
	}

	return exception.WithHint(
		exception.CommandError("Homebrew or the go command installed this Serenity, so it has to replace it"),
		"run "+kind.command(to),
	)
}

func installRelease(ctx context.Context, exe, to string) error {
	data, err := download(ctx, to)
	if errors.Is(err, errNotFound) {
		return exception.WithHint(
			exception.CommandError("there is no Serenity %s for %s/%s", to, runtime.GOOS, runtime.GOARCH),
			"the versions are in "+releasesURL,
		)
	}

	if err != nil {
		return exception.InternalError("could not download Serenity %s: %w", to, err)
	}

	describe(ctx, to)
	done("the archive has the checksum of the release")

	if err := replace(exe, data); err != nil {
		err = exception.InternalError("could not replace %s: %w", exe, err)
		if errors.Is(err, fs.ErrPermission) {
			err = exception.WithHint(err, "run it as a user that can write there")
		}

		return err // @serenity-ignore error-not-wrapped: wrapped above
	}

	done("replaced %s", exe)

	return nil
}
