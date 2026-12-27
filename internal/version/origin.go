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
