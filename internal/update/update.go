// Package update replaces the running binary with another release, and tells of new ones.
package update

import (
	"context"
	"errors"
	"io/fs"
	"runtime"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
)

const releasesURL = "https://" + module + "/releases"

// Install puts a release, or the latest one with "", in the place of the running binary. One
// that Homebrew or the go command installed is theirs to replace: the error has the command.
func Install(ctx context.Context, wanted string) error {
	exe, kind, err := findInstall()
	if err != nil {
		return exception.InternalError("could not find the running binary: %w", err)
	}

	if kind == fromSource {
		return exception.WithHint(
			exception.CommandError("this Serenity was built from source, so it is not replaced"),
			"run "+fromGoInstall.command("")+", or download a release from "+releasesURL,
		)
	}

	target, ok, err := findTarget(ctx, wanted)
	if err != nil || !ok {
		return err // @serenity-ignore error-not-wrapped: already a CLI error, with its kind and context
	}

	if kind != fromRelease {
		return managedError(kind, wanted)
	}

	return installRelease(ctx, exe, target)
}

// Check prints whether there is a newer release, and the command that installs it.
func Check(ctx context.Context) error {
	_, kind, err := findInstall()
	if err != nil {
		return exception.InternalError("could not find the running binary: %w", err)
	}

	newer, ok, err := findNewer(ctx)
	if ok {
		render.Infof("%s", news(newer.String(), kind))
	}

	return err // @serenity-ignore error-not-wrapped: already a CLI error, with its kind and context
}

// news is the line that tells of a newer version.
func news(newer string, kind installKind) string {
	return "Serenity " + newer + " is available (this is " + version.Version + "). Run " + kind.command("")
}

// findTarget returns the version to install: wanted, or the latest one with "". ok is false when
// this binary already is that one, and it says so.
func findTarget(ctx context.Context, wanted string) (target semver, ok bool, err error) {
	if wanted == "" {
		return findNewer(ctx)
	}

	target, ok = parseVersion(wanted)
	if !ok {
		return semver{}, false, exception.WithHint(
			exception.CommandError("%q is not a version", wanted), "write one such as v0.3.1",
		)
	}

	if target.String() == version.Version {
		render.Infof("Serenity %s is already installed", version.Version)
		return semver{}, false, nil
	}

	return target, true, nil
}

// findNewer returns the latest release. When it is not newer than this binary, or there is none,
// ok is false and it says so.
func findNewer(ctx context.Context) (latest semver, ok bool, err error) {
	latest, ok, err = latestRelease(ctx)
	if err != nil {
		return semver{}, false, exception.InternalError("could not look for a new version: %w", err)
	}

	if !ok {
		render.Infof("no version of Serenity has been released yet")
		return semver{}, false, nil
	}

	if !isNewer(latest) {
		render.Infof("Serenity %s is up to date", version.Version)
		return semver{}, false, nil
	}

	return latest, true, nil
}

func isNewer(v semver) bool {
	current, ok := parseVersion(version.Version)
	return ok && v.compare(current) > 0
}

func managedError(kind installKind, wanted string) error {
	owner := "the go command"

	if kind == fromHomebrew {
		owner = "Homebrew"

		if wanted != "" {
			return exception.WithHint(
				exception.CommandError("Homebrew installed this Serenity, and it only has the latest version"),
				"download "+wanted+" from "+releasesURL,
			)
		}
	}

	return exception.WithHint(
		exception.CommandError("%s installed this Serenity, so it has to replace it", owner),
		"run "+kind.command(wanted),
	)
}

func installRelease(ctx context.Context, exe string, v semver) error {
	render.Infof("downloading Serenity %s", v)

	data, err := download(ctx, v)
	if errors.Is(err, errNotFound) {
		return exception.WithHint(
			exception.CommandError("there is no Serenity %s for %s/%s", v, runtime.GOOS, runtime.GOARCH),
			"the versions are in "+releasesURL,
		)
	}

	if err != nil {
		return exception.InternalError("could not download Serenity %s: %w", v, err)
	}

	if err := replace(exe, data); err != nil {
		err = exception.InternalError("%w", err)
		if errors.Is(err, fs.ErrPermission) {
			err = exception.WithHint(err, "run it as a user that can write to "+exe)
		}

		return err // @serenity-ignore error-not-wrapped: wrapped above
	}

	render.Successf("replaced Serenity %s with %s", version.Version, v)

	return nil
}
