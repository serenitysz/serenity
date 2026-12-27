package update

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
)

const (
	// checkEvery is how long the latest version found stands before looking for it again.
	checkEvery = 24 * time.Hour
	fileMode   = os.FileMode(0o644)
	dirMode    = os.FileMode(0o755)
)

// Notify tells of a newer version on stderr, when a person reads it. It never waits for the
// network: it says what the last check found, and once a day starts another in a process of its
// own, for the runs that come after.
func Notify() {
	if version.BuiltBy == version.Source || !wantsNews() || !isTerminal(os.Stdout) || !isTerminal(os.Stderr) {
		return
	}

	path, err := statePath()
	if err != nil {
		return
	}

	latest, stale := readState(path)

	if latest, ok := parseVersion(latest); ok && isNewer(latest) {
		if _, kind, err := findInstall(); err == nil {
			render.Logf(os.Stderr, render.Info, "Serenity %s is available (this is %s). Run %s",
				render.Paint(latest, render.Green, false), version.Version, render.Paint(kind.command(""), render.Bold, false))
		}
	}

	if stale {
		startCheck(path, latest)
	}
}

func wantsNews() bool {
	ci := os.Getenv("CI")

	return os.Getenv("SERENITY_NO_UPDATE_NOTIFIER") == "" && (ci == "" || ci == "false") &&
		os.Getenv("TEAMCITY_VERSION") == ""
}

// isTerminal is render.IsTerminal without the null device, which is a character device too.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	null, nullErr := os.Stat(os.DevNull)

	return render.IsTerminal(f) && err == nil && nullErr == nil && !os.SameFile(info, null)
}

// statePath returns the file with the latest version that a check found. Its modification time
// is that of the check.
func statePath() (string, error) {
	const name = "latest-version"

	if dir := os.Getenv("SERENITY_CACHE_DIR"); dir != "" {
		return filepath.Join(dir, name), nil
	}

	dir, err := os.UserCacheDir()

	return filepath.Join(dir, "serenity", name), err
}

// readState returns the version in the file at path, and whether to look for a newer one.
func readState(path string) (latest string, stale bool) {
	info, err := os.Stat(path)
	if err != nil {
		return "", true
	}

	data, err := os.ReadFile(path)
	age := time.Since(info.ModTime())

	return string(data), err != nil || age < 0 || age >= checkEvery
}

// startCheck starts a process that looks for the latest version and outlives this one. It writes
// the version again first, as if checked: without a network, the next check is still a day later.
func startCheck(path, latest string) {
	exe, err := os.Executable()
	if err != nil || os.MkdirAll(filepath.Dir(path), dirMode) != nil ||
		os.WriteFile(path, []byte(latest), fileMode) != nil {
		return
	}

	cmd := exec.Command(exe, "update", "--refresh")
	cmd.SysProcAttr = detached()

	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}

// Refresh finds the latest version, for the next Notify.
func Refresh(ctx context.Context) error {
	path, err := statePath()
	if err != nil {
		return err // @serenity-ignore no-unwrapped-errors: nobody sees the errors of this process
	}

	latest, err := latestRelease(ctx)
	if err != nil || latest == "" {
		return err // @serenity-ignore no-unwrapped-errors: see above
	}

	return os.WriteFile(path, []byte(latest), fileMode)
}
