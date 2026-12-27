package update

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/serenitysz/serenity/internal/version"
)

const module = "github.com/serenitysz/serenity"

// installKind is how the running binary was installed, which decides what updates it.
type installKind uint8

const (
	fromSource installKind = iota
	fromRelease
	fromHomebrew
	fromGoInstall
	fromGoTool
)

// findInstall returns the path of the running binary, without symbolic links, and how it was
// installed.
func findInstall() (exe string, kind installKind, err error) {
	exe, err = os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}

	return exe, installOf(filepath.ToSlash(exe), version.BuiltBy), err
}

func installOf(exe string, origin version.Origin) installKind {
	switch {
	case strings.Contains(exe, "/Cellar/") || strings.Contains(exe, "/Caskroom/"):
		return fromHomebrew
	case origin == version.Source:
		return fromSource
	case origin == version.Release:
		return fromRelease
	case strings.Contains(exe, "/go-build") || strings.HasSuffix(path.Dir(exe), "-d"):
		// The go command keeps the tools it built in go-build/0a/0a1b...-d, in GOCACHE.
		return fromGoTool
	}

	return fromGoInstall
}

// command returns what updates the installation to a version, or to the latest one with "".
func (k installKind) command(to string) string {
	at := "@latest"
	if to != "" {
		at = "@v" + to
	}

	switch k {
	case fromHomebrew:
		return "brew upgrade serenity"
	case fromGoTool:
		return "go get -tool " + module + at
	case fromRelease:
		return "serenity update"
	}

	return "go install " + module + at
}
