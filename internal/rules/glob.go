package rules

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// RelPath is how a file is matched against globs: its path relative to root with forward slashes,
// or its absolute path when it lies outside root.
func RelPath(root, file string) string {
	if root != "" {
		rel, err := filepath.Rel(root, file)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel)
		}
	}

	return filepath.ToSlash(file)
}

// Glob is a pattern of the config that matches files, compiled once: its segments, with ** standing
// for any number of directories, and whether it only matches directories.
type Glob struct {
	segments []string
	dirOnly  bool
}

// CompileGlob reads a pattern as .gitignore does. A pattern with a slash at its start or in
// its middle is anchored at the config folder; one without matches a name at any depth. A
// leading ./ is the same anchor, and a trailing / matches only directories. A pattern that
// matches a directory covers everything below it. *, ? and [...] work as in path.Match within
// one segment.
func CompileGlob(pattern string) Glob {
	p := strings.TrimPrefix(pattern, "./")
	dirOnly := strings.HasSuffix(p, "/")
	p = strings.TrimSuffix(p, "/")
	anchored := strings.Contains(p, "/")
	p = strings.TrimPrefix(p, "/")

	if !anchored {
		return Glob{segments: []string{"**", p}, dirOnly: dirOnly}
	}

	return Glob{segments: strings.Split(p, "/"), dirOnly: dirOnly}
}

// CompileGlobs compiles a list of patterns.
func CompileGlobs(patterns []string) []Glob {
	compiled := make([]Glob, len(patterns))
	for i, pattern := range patterns {
		compiled[i] = CompileGlob(pattern)
	}

	return compiled
}

// MatchDir reports whether the glob covers everything in a directory, given as in Match.
func (g Glob) MatchDir(dir []string) bool {
	return matchSegments(g.segments, dir, false)
}

// Match reports whether the glob matches a path from RelPath, split at its slashes.
func (g Glob) Match(file []string) bool {
	return matchSegments(g.segments, file, g.dirOnly)
}

// matchSegments matches pattern against file one segment at a time. A pattern used up before
// the file matched one of its directories, which covers the rest; dirOnly requires that.
func matchSegments(pattern, file []string, dirOnly bool) bool {
	for len(pattern) > 0 {
		if pattern[0] == "**" {
			for len(pattern) > 0 && pattern[0] == "**" {
				pattern = pattern[1:]
			}

			if len(pattern) == 0 {
				return true
			}

			for i := range file {
				if matchSegments(pattern, file[i:], dirOnly) {
					return true
				}
			}

			return false
		}

		if len(file) == 0 {
			return false
		}

		if ok, _ := path.Match(pattern[0], file[0]); !ok {
			return false
		}

		pattern, file = pattern[1:], file[1:]
	}

	return len(file) > 0 || !dirOnly
}

// ValidateGlob reports a pattern that can never match: malformed, empty, or with a
// segment that is empty, . or .., since globs cannot leave the config folder.
func ValidateGlob(pattern string) error {
	if pattern == "" {
		return errors.New("a glob is empty")
	}

	for _, segment := range CompileGlob(pattern).segments {
		switch segment {
		case "", ".", "..":
			return fmt.Errorf("glob %q can match no file: it is relative to the config folder", pattern)
		}

		if _, err := path.Match(segment, ""); err != nil {
			return fmt.Errorf("glob %q is malformed: %w", pattern, err)
		}
	}

	return nil
}
