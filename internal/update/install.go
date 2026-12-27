package update

import (
	"os"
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

	return exe, installOf(exe, version.BuiltBy), err
}

func installOf(exe string, origin version.Origin) installKind {
	path := filepath.ToSlash(exe)

	switch {
	case strings.Contains(path, "/Cellar/") || strings.Contains(path, "/Caskroom/"):
		return fromHomebrew
	case origin == version.Source:
		return fromSource
	case origin == version.Release:
		return fromRelease
	case inBuildCache(path):
		return fromGoTool
	}

	return fromGoInstall
}

// hashDigits is the length of a SHA-256 in hexadecimal, which names the entries of the build cache.
const hashDigits = 64

// inBuildCache reports whether path is where the go command keeps the tools it built, such as
// go-build/0a/0a1b...-d/serenity, or the temporary directory of go run.
func inBuildCache(path string) bool {
	dir := path[:max(0, strings.LastIndexByte(path, '/'))]
	hash, found := strings.CutSuffix(dir[strings.LastIndexByte(dir, '/')+1:], "-d")

	return found && len(hash) == hashDigits && strings.Trim(hash, "0123456789abcdef") == "" ||
		strings.Contains(path, "/go-build")
}

// command returns what updates the installation to a version, or to the latest one with "".
func (k installKind) command(to string) string {
	at := "latest"
	if to != "" {
		at = "v" + strings.TrimPrefix(to, "v")
	}

	switch k {
	case fromHomebrew:
		return "brew upgrade serenity"
	case fromGoTool:
		return "go get -tool " + module + "@" + at
	case fromRelease:
		return strings.TrimSpace("serenity update " + to)
	}

	return "go install " + module + "@" + at
}
