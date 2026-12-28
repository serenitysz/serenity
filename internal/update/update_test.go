package update

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/version"
)

func TestVersionOrder(t *testing.T) {
	t.Parallel()

	// In order, as semver.org has them.
	ordered := []string{
		"0.0.0-20260102150405-abcdef123456", "0.1.0-alpha", "v0.1.0-alpha.1", "0.1.0-alpha.beta", "0.1.0-beta",
		"0.1.0-beta.2", "0.1.0-beta.11", "0.1.0-rc.1", "0.1.0", "0.1.1-0.20260102150405-abcdef123456", "0.1.1",
		"0.2.0", "0.10.0", "1.0.0", "v1.0.1+build.5",
	}

	for i, a := range ordered {
		for j, b := range ordered {
			v, ok := parseVersion(a)
			w, ok2 := parseVersion(b)

			if got, want := compareVersions(v, w), min(max(i-j, -1), 1); !ok || !ok2 || got != want {
				t.Errorf("%s and %s: got %d, want %d", a, b, got, want)
			}
		}
	}

	for _, s := range []string{"", "v", "1", "1.2", "1.2.3.4", "1.2.x", "-1.2.3", "1.2.3-", "1.2.3-a/../b", "latest", "(devel)"} {
		if v, ok := parseVersion(s); ok {
			t.Errorf("%q: got %s", s, v)
		}
	}
}

func TestInstallOf(t *testing.T) {
	t.Parallel()

	for path, want := range map[string][3]installKind{ // from source, from a release, from a module
		"/usr/local/bin/serenity":                          {fromSource, fromRelease, fromGoInstall},
		"/home/ana/go/bin/serenity":                        {fromSource, fromRelease, fromGoInstall},
		"/opt/homebrew/Cellar/serenity/0.2.0/bin/serenity": {fromHomebrew, fromHomebrew, fromHomebrew},
		"/opt/homebrew/Caskroom/serenity/0.2.0/serenity":   {fromHomebrew, fromHomebrew, fromHomebrew},
		"/home/ana/.cache/go-build/0a/0a1b-d/serenity":     {fromSource, fromRelease, fromGoTool},
		"/var/cache/go/0a/0a1b-d/serenity":                 {fromSource, fromRelease, fromGoTool},
		"/tmp/go-build123/b001/exe/serenity":               {fromSource, fromRelease, fromGoTool},
		"serenity":                                         {fromSource, fromRelease, fromGoInstall},
	} {
		for i, origin := range []version.Origin{version.Source, version.Release, version.Module} {
			if got := installOf(path, origin); got != want[i] {
				t.Errorf("%s of origin %d: got %d, want %d", path, origin, got, want[i])
			}
		}
	}
}

func TestReplace(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := filepath.Join(dir, "serenity")

	if err := os.WriteFile(exe, []byte("old"), 0o750); err != nil {
		t.Fatal(err)
	}

	for _, content := range []string{"new", "newer"} {
		if err := replace(exe, []byte(content)); err != nil {
			t.Fatal(err)
		}

		if got, err := os.ReadFile(exe); err != nil || string(got) != content {
			t.Errorf("got %q, %v, want %q", got, err, content)
		}
	}

	if info, err := os.Stat(exe); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o750 {
		t.Errorf("the mode changed: %v, %v", info.Mode(), err)
	}

	left, err := filepath.Glob(filepath.Join(dir, "*"))
	left = slices.DeleteFunc(left, func(path string) bool { return strings.HasSuffix(path, ".old") })

	if hidden, _ := filepath.Glob(filepath.Join(dir, ".*")); err != nil || len(left) != 1 || len(hidden) != 0 {
		t.Errorf("files left behind: %v, %v, %v", left, hidden, err)
	}

	if err := replace(filepath.Join(dir, "none"), nil); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("without a binary: got %v", err)
	}
}

// An editor or a hook can start serenity at any time, also while an update replaces it.
func TestReplace_WhileItStarts(t *testing.T) {
	t.Parallel()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	program, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	started := filepath.Join(dir, "started.exe")

	if err := os.WriteFile(started, program, 0o755); err != nil {
		t.Fatal(err)
	}

	var starts sync.WaitGroup

	ctx, stop := context.WithCancel(t.Context())
	defer func() {
		stop()
		starts.Wait()
	}()

	for range 4 {
		starts.Go(func() {
			for ctx.Err() == nil {
				_ = exec.Command(started, "-test.run=^$").Run()
			}
		})
	}

	for i := range 50 {
		exe := filepath.Join(dir, strconv.Itoa(i), "serenity.exe")

		err := errors.Join(os.Mkdir(filepath.Dir(exe), 0o755), os.Link(started, exe))
		if err != nil {
			t.Fatal(err)
		}

		if err := replace(exe, []byte("new")); err != nil {
			t.Errorf("update %d: %v", i, err)
		}
	}
}

func TestReplaceKeepsTheBinaryWhenItCannotWrite(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("the permissions of a directory do not stop this user")
	}

	dir := t.TempDir()
	exe := filepath.Join(dir, "serenity")

	if err := errors.Join(os.WriteFile(exe, []byte("old"), 0o755), os.Chmod(dir, 0o555)); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)

	if err := replace(exe, []byte("new")); !errors.Is(err, os.ErrPermission) {
		t.Errorf("got %v", err)
	}

	if got, err := os.ReadFile(exe); err != nil || string(got) != "old" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestReadState(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "latest-version")

	if latest, stale := readState(path); latest != "" || !stale {
		t.Errorf("without a file: got %q, %v", latest, stale)
	}

	if err := os.WriteFile(path, []byte("0.2.0"), 0o600); err != nil {
		t.Fatal(err)
	}

	for age, want := range map[time.Duration]bool{0: false, 23 * time.Hour: false, 25 * time.Hour: true, -time.Hour: true} {
		at := time.Now().Add(-age)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}

		if latest, stale := readState(path); latest != "0.2.0" || stale != want {
			t.Errorf("%s later: got %q, %v, want %v", age, latest, stale, want)
		}
	}
}

func TestWantsNews(t *testing.T) {
	for _, tt := range []struct {
		key, value string
		want       bool
	}{
		{"", "", true},
		{"SERENITY_NO_UPDATE_NOTIFIER", "1", false},
		{"CI", "true", false},
		{"CI", "false", true},
		{"TEAMCITY_VERSION", "2026.1", false},
	} {
		for _, key := range []string{"SERENITY_NO_UPDATE_NOTIFIER", "CI", "TEAMCITY_VERSION"} {
			t.Setenv(key, "")
		}

		if tt.key != "" {
			t.Setenv(tt.key, tt.value)
		}

		if got := wantsNews(); got != tt.want {
			t.Errorf("%s=%s: got %v", tt.key, tt.value, got)
		}
	}
}

func TestRefresh(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SERENITY_CACHE_DIR", dir)

	serveReleases(t, "v0.2.0", nil)

	if err := Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}

	if latest, stale := readState(filepath.Join(dir, "latest-version")); latest != "0.2.0" || stale {
		t.Errorf("got %q, %v", latest, stale)
	}
}

func TestManagedErrorHasTheCommand(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		kind   installKind
		wanted string
		want   string
	}{
		{fromHomebrew, "", "brew upgrade serenity"},
		{fromHomebrew, "0.3.1", "go install github.com/serenitysz/serenity@v0.3.1"},
		{fromGoInstall, "", "go install github.com/serenitysz/serenity@latest"},
		{fromGoInstall, "0.3.1", "go install github.com/serenitysz/serenity@v0.3.1"},
		{fromGoTool, "v0.3.1", "go get -tool github.com/serenitysz/serenity@v0.3.1"},
	} {
		err := managedError(tt.kind, tt.wanted, "0.3.1")
		if got := err.(elsewhere).steps[0].text; got != tt.want || exception.ExitCode(err) != exception.ExitUsage {
			t.Errorf("%d, %q: got %q and the exit code %d, want %q", tt.kind, tt.wanted, got, exception.ExitCode(err), tt.want)
		}
	}
}

func TestSourceBuildsAreAnError(t *testing.T) {
	t.Parallel()

	if got := exception.ExitCode(fromSourceError); got != exception.ExitUsage {
		t.Errorf("got the exit code %d", got)
	}
}
