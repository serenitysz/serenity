package update

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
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

			if want := min(max(i-j, -1), 1); !ok || !ok2 || v.compare(w) != want {
				t.Errorf("%s and %s: got %d, want %d", a, b, v.compare(w), want)
			}
		}
	}

	for _, s := range []string{"", "v", "1", "1.2", "1.2.3.4", "1.2.x", "-1.2.3", "1.2.3-", "1.2.3-a/../b", "latest", "(devel)", "1.2.99999999999999999999"} {
		if v, ok := parseVersion(s); ok {
			t.Errorf("%q: got %s", s, v)
		}
	}
}

func TestInstallOf(t *testing.T) {
	t.Parallel()

	hash := strings.Repeat("0a", 32)

	for path, want := range map[string][3]installKind{ // from source, from a release, from a module
		"/usr/local/bin/serenity":                                {fromSource, fromRelease, fromGoInstall},
		"/home/ana/go/bin/serenity":                              {fromSource, fromRelease, fromGoInstall},
		"/opt/homebrew/Cellar/serenity/0.2.0/bin/serenity":       {fromHomebrew, fromHomebrew, fromHomebrew},
		"/opt/homebrew/Caskroom/serenity/0.2.0/serenity":         {fromHomebrew, fromHomebrew, fromHomebrew},
		"/home/ana/.cache/go-build/0a/" + hash + "-d/serenity":   {fromSource, fromRelease, fromGoTool},
		"/var/cache/go/0a/" + hash + "-d/serenity":               {fromSource, fromRelease, fromGoTool},
		"/tmp/go-build123/b001/exe/serenity":                     {fromSource, fromRelease, fromGoTool},
		"/home/ana/go/bin/" + strings.Repeat("z", 64) + "-d/ser": {fromSource, fromRelease, fromGoInstall},
		"serenity": {fromSource, fromRelease, fromGoInstall},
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
	now := time.Now()

	if latest, stale := readState(path, now); latest != "" || !stale {
		t.Errorf("without a file: got %q, %v", latest, stale)
	}

	if err := os.WriteFile(path, []byte("0.2.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for age, want := range map[time.Duration]bool{0: false, 23 * time.Hour: false, 24 * time.Hour: true, -time.Hour: true} {
		if err := os.Chtimes(path, now, now); err != nil {
			t.Fatal(err)
		}

		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}

		if latest, stale := readState(path, info.ModTime().Add(age)); latest != "0.2.0" || stale != want {
			t.Errorf("%s later: got %q, %v, want %v", age, latest, stale, want)
		}
	}
}

func TestWantsNews(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		env  map[string]string
		want bool
	}{
		"nothing set": {nil, true},
		"disabled":    {map[string]string{"SERENITY_NO_UPDATE_NOTIFIER": "1"}, false},
		"CI":          {map[string]string{"CI": "true"}, false},
		"CI=false":    {map[string]string{"CI": "false"}, true},
		"TeamCity":    {map[string]string{"TEAMCITY_VERSION": "2026.1"}, false},
	} {
		if got := wantsNews(func(key string) string { return tt.env[key] }); got != tt.want {
			t.Errorf("%s: got %v", name, got)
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

	if latest, stale := readState(filepath.Join(dir, "latest-version"), time.Now().Add(time.Minute)); latest != "0.2.0" || stale {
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
		{fromHomebrew, "", "run brew upgrade serenity"},
		{fromHomebrew, "0.3.1", "download 0.3.1 from https://github.com/serenitysz/serenity/releases"},
		{fromGoInstall, "", "run go install github.com/serenitysz/serenity@latest"},
		{fromGoInstall, "0.3.1", "run go install github.com/serenitysz/serenity@v0.3.1"},
		{fromGoTool, "v0.3.1", "run go get -tool github.com/serenitysz/serenity@v0.3.1"},
	} {
		if got := exception.Hint(managedError(tt.kind, tt.wanted)); got != tt.want {
			t.Errorf("%d, %q: got %q, want %q", tt.kind, tt.wanted, got, tt.want)
		}
	}
}
