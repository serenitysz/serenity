package update

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
)

const (
	disabledEnv = "SERENITY_NO_UPDATE_NOTIFIER"
	// checkEvery is how long the latest version found stands before looking for it again.
	checkEvery = 24 * time.Hour
	stateMode  = os.FileMode(0o644)
	stateDir   = os.FileMode(0o755)
)

// Notify tells of a newer version on stderr, when a person reads it. It never waits for the
// network: it says what the last check found, and once a day starts another in a process of its
// own, for the runs that come after.
func Notify() {
	if version.BuiltBy == version.Source || !wantsNews(os.Getenv) || !readsOutput(os.Stdout) || !readsOutput(os.Stderr) {
		return
	}

	path, err := statePath(os.Getenv)
	if err != nil {
		return
	}

	latest, stale := readState(path, time.Now())

	if v, ok := parseVersion(latest); ok && isNewer(v) {
		if _, kind, err := findInstall(); err == nil {
			render.Logf(os.Stderr, render.Info, "%s", news(v.String(), kind))
		}
	}

	if stale {
		startCheck(path)
	}
}

func wantsNews(getenv func(string) string) bool {
	ci := getenv("CI")
	return getenv(disabledEnv) == "" && (ci == "" || ci == "false") && getenv("TEAMCITY_VERSION") == ""
}

// readsOutput reports whether f is a terminal. The null device is a character device too.
func readsOutput(f *os.File) bool {
	if !render.IsTerminal(f) {
		return false
	}

	info, err := f.Stat()
	null, nullErr := os.Stat(os.DevNull)

	return err == nil && nullErr == nil && !os.SameFile(info, null)
}

// statePath returns the file with the latest version that a check found. Its modification time
// is that of the check.
func statePath(getenv func(string) string) (string, error) {
	dir := getenv("SERENITY_CACHE_DIR")
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return "", err
		}

		dir = filepath.Join(base, "serenity")
	}

	return filepath.Join(dir, "latest-version"), nil
}

// readState returns the version in the file at path, and whether to look for a newer one.
func readState(path string, now time.Time) (latest string, stale bool) {
	info, err := os.Stat(path)
	if err != nil {
		return "", true
	}

	data, err := os.ReadFile(path)
	age := now.Sub(info.ModTime())

	return strings.TrimSpace(string(data)), err != nil || age < 0 || age >= checkEvery
}

// startCheck starts a process that looks for the latest version and outlives this one. It marks
// the check as done first: without a network, the next one is still a day later.
func startCheck(path string) {
	now := time.Now()

	if err := os.Chtimes(path, now, now); err != nil {
		if os.MkdirAll(filepath.Dir(path), stateDir) != nil || os.WriteFile(path, nil, stateMode) != nil {
			return
		}
	}

	exe, err := os.Executable()
	if err != nil {
		return
	}

	cmd := exec.Command(exe, "update", "--refresh")
	cmd.Dir = filepath.Dir(path) // so it does not hold the directory of the run
	cmd.SysProcAttr = detached()

	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}

// Refresh finds the latest version, for the next Notify. Nobody sees its errors.
func Refresh(ctx context.Context) error {
	path, err := statePath(os.Getenv)
	if err != nil {
		return err // @serenity-ignore error-not-wrapped: nobody reads it
	}

	latest, ok, err := latestRelease(ctx)
	if err != nil || !ok {
		return err // @serenity-ignore error-not-wrapped: nobody reads it
	}

	return os.WriteFile(path, []byte(latest.String()+"\n"), stateMode)
}
