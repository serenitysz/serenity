// Package e2e runs serenity as a person, a CI job or an agent does: the real binary, in a real folder.
//
// Most of it is in the scripts of testdata, one text file each. What script_test.go says about them is all
// there is to know to write one.
package e2e

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write what the commands print into the scripts")

// The binary says that it is this release, and looks for others at hosts that do not exist: only a script
// with a server of its own finds them.
const (
	module      = "github.com/serenitysz/serenity"
	thisVersion = "1.2.3"
	releaseSite = "http://releases.test"
	releaseAPI  = "http://api.releases.test"
)

// serenity is the binary that the tests run, and tools the folder that is their whole PATH. It only has git.
var serenity, tools string

func TestMain(m *testing.M) {
	flag.Parse()

	dir, err := os.MkdirTemp("", "serenity-e2e-")
	if err == nil {
		err = prepare(dir)
	}

	code := 1

	if err == nil {
		code = m.Run()
	} else {
		fmt.Fprintln(os.Stderr, err)
	}

	_ = os.RemoveAll(dir)

	os.Exit(code)
}

// prepare builds serenity and collects the tools in dir.
func prepare(dir string) error {
	serenity = filepath.Join(dir, "serenity"+exe())

	set := "-X " + module + "/internal/version.Version=" + thisVersion +
		" -X " + module + "/internal/version.Commit=" + strings.Repeat("0123456789", 4) +
		" -X " + module + "/internal/update.site=" + releaseSite +
		" -X " + module + "/internal/update.api=" + releaseAPI

	args := []string{"build", "-o", serenity, "-ldflags", set}
	if raceDetector() {
		args = append(args, "-race")
	}

	if coverage() != "" {
		args = append(args, "-cover", "-coverpkg="+module+"/...")
	}

	if out, err := exec.Command("go", append(args, module)...).CombinedOutput(); err != nil {
		return fmt.Errorf("could not build serenity: %w\n%s", err, out)
	}

	git, err := exec.LookPath("git")
	if err != nil {
		return nil // the scripts that need it are skipped
	}

	// The folder of git often has a browser too, which serenity docs would open.
	if tools = filepath.Join(dir, "tools"); runtime.GOOS == "windows" {
		tools = filepath.Dir(git)
		return nil
	}

	return errors.Join(os.Mkdir(tools, 0o755), os.Symlink(git, filepath.Join(tools, "git")))
}

// coverage is where each run of serenity writes which code it reaches, or "" when nobody asked for it.
// GOCOVERDIR=<folder> go test ./internal/e2e tells what no test here reaches: see go tool covdata. go test -cover
// sets the variable too, but does not read what serenity writes there. And of those that start in the same
// moment one can fail, as Go gives both files the same name.
func coverage() string {
	if testing.CoverMode() != "" {
		return ""
	}

	return os.Getenv("GOCOVERDIR")
}

func exe() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}

	return ""
}

// raceDetector reports whether the tests run with -race. The binary then has it too.
func raceDetector() bool {
	info, _ := debug.ReadBuildInfo()

	for _, setting := range info.Settings {
		if setting.Key == "-race" {
			return setting.Value == "true"
		}
	}

	return false
}
