package version

import (
	"runtime/debug"
	"strings"
)

// Origin is what built the running binary.
type Origin uint8

const (
	// Source is a build of a checkout, such as go build in this repository.
	Source Origin = iota
	// Release is a build that the releases page has.
	Release
	// Module is a build of a published version by the go command: go install, go tool or go run.
	Module
)

// BuiltBy is the origin of this binary.
var BuiltBy = Source

// init gives a binary that the go command built the version of its module: only releases are
// linked with one.
func init() {
	if Commit != sourceCommit {
		BuiltBy = Release
		return
	}

	// Only a module that was downloaded has a checksum.
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Sum != "" {
		BuiltBy = Module
		Version = strings.TrimPrefix(info.Main.Version, "v")
		Commit = "unknown"
	}
}

// shortHash is how many digits of a commit are shown, as git does.
const shortHash = 7

// ShortCommit returns the first digits of a commit.
func ShortCommit(commit string) string { return commit[:min(shortHash, len(commit))] }

// BuiltAt says what this binary was built from: a release, or source, with the commit when it is
// known.
func BuiltAt() (at string) {
	switch {
	case BuiltBy == Release:
		return "commit " + ShortCommit(Commit)
	case BuiltBy == Module:
		return "installed by the go command"
	}

	at = "built from source"

	info, _ := debug.ReadBuildInfo()
	if info == nil {
		return at
	}

	// The revision comes before whether it was modified.
	for _, s := range info.Settings {
		switch {
		case s.Key == "vcs.revision":
			at += " at " + ShortCommit(s.Value)
		case s.Key == "vcs.modified" && s.Value == "true":
			at += ", with changes"
		}
	}

	return at
}
