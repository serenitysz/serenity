package linter

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/readfile"
)

// otherFiles holds the sources next to a package's files that the run does not lint: the rest
// of the package when the target is one file, the ones that the config excludes or that are
// over the size limit, and assembly, which can change a variable too.
type otherFiles struct {
	sources [][]byte
}

// readOtherFiles reads the files in the directory of paths that are not in it. One that cannot
// be read is left out.
func readOtherFiles(paths []string) *otherFiles {
	others := &otherFiles{}

	if len(paths) == 0 {
		return others
	}

	dir := filepath.Dir(paths[0])

	entries, err := os.ReadDir(dir)
	if err != nil {
		return others
	}

	linted := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		linted[filepath.Base(path)] = struct{}{}
	}

	for _, entry := range entries {
		name := entry.Name()
		assembly := strings.HasSuffix(name, ".s")

		if _, ok := linted[name]; ok || entry.IsDir() || !assembly && !strings.HasSuffix(name, ".go") {
			continue
		}

		src, err := readfile.Into(nil, filepath.Join(dir, name))
		if err != nil {
			continue
		}

		if assembly {
			// ·name is the name of the package, and the dot would look like part of it.
			src = bytes.ReplaceAll(src, []byte("·"), []byte(" "))
		}

		others.sources = append(others.sources, src)
	}

	return others
}

// isLinkname reports whether a //go:linkname comment gives other packages access to name.
func isLinkname(sources [][]byte, name string) bool {
	comment := []byte("//go:linkname " + name)

	return slices.ContainsFunc(sources, func(src []byte) bool { return bytes.Contains(src, comment) })
}
