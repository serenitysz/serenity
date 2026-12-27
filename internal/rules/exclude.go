package rules

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

// ExcludePath is how a file is matched against rule exclude patterns: its path relative to
// root with forward slashes, or its absolute path when it lies outside root.
func ExcludePath(root, file string) string {
	if root != "" {
		rel, err := filepath.Rel(root, file)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel)
		}
	}

	return filepath.ToSlash(file)
}

// ExcludePattern is an exclude pattern compiled once: its segments, with ** standing for any
// number of directories, and whether it only matches directories.
type ExcludePattern struct {
	segments []string
	dirOnly  bool
}

// CompileExclude reads a pattern as .gitignore does. A pattern with a slash at its start or in
// its middle is anchored at the config folder; one without matches a name at any depth. A
// leading ./ is the same anchor, and a trailing / matches only directories. A pattern that
// matches a directory covers everything below it.
func CompileExclude(pattern string) ExcludePattern {
	p := strings.TrimPrefix(pattern, "./")
	dirOnly := strings.HasSuffix(p, "/")
	p = strings.TrimSuffix(p, "/")
	anchored := strings.Contains(p, "/")
	p = strings.TrimPrefix(p, "/")

	if !anchored {
		return ExcludePattern{segments: []string{"**", p}, dirOnly: dirOnly}
	}

	return ExcludePattern{segments: strings.Split(p, "/"), dirOnly: dirOnly}
}

// CompileExcludes compiles a list of patterns.
func CompileExcludes(patterns []string) []ExcludePattern {
	compiled := make([]ExcludePattern, len(patterns))
	for i, pattern := range patterns {
		compiled[i] = CompileExclude(pattern)
	}

	return compiled
}

// MatchDir reports whether the pattern covers everything in a directory, given as in Match.
func (p ExcludePattern) MatchDir(dir []string) bool {
	return matchSegments(p.segments, dir, false)
}

// Match reports whether the pattern matches a path from ExcludePath, split at its slashes.
func (p ExcludePattern) Match(file []string) bool {
	return matchSegments(p.segments, file, p.dirOnly)
}

// MatchExclude reports whether an exclude pattern matches a path from ExcludePath. See
// CompileExclude for how patterns read; *, ? and [...] work as in path.Match within one
// segment.
func MatchExclude(pattern, file string) bool {
	return CompileExclude(pattern).Match(strings.Split(file, "/"))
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

// ValidateExclude reports a pattern that can never match: malformed, empty, or with a
// segment that is empty, . or .., since patterns cannot leave the config folder.
func ValidateExclude(pattern string) error {
	if pattern == "" {
		return fmt.Errorf("an exclude pattern is empty")
	}

	for _, segment := range CompileExclude(pattern).segments {
		switch segment {
		case "", ".", "..":
			return fmt.Errorf("exclude pattern %q can match no file: it is relative to the config folder", pattern)
		}

		if _, err := path.Match(segment, ""); err != nil {
			return fmt.Errorf("exclude pattern %q is malformed: %w", pattern, err)
		}
	}

	return nil
}
