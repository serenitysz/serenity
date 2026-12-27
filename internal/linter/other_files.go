package linter

import (
	"go/ast"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// otherFiles holds the files next to a package's that the run does not lint: the rest of the
// package when the target is one file, the ones that the config excludes or that are over the
// size limit, and assembly, which can change a variable too.
type otherFiles struct {
	inputs []packageInput
	// incomplete is set when one of them could not be read.
	incomplete bool
}

// readOtherFiles reads the files in the directory of paths that are not in it.
func readOtherFiles(paths []string) *otherFiles {
	others, err := probeOtherFiles(paths)
	if err != nil || loadPackageSources(others) != nil {
		return &otherFiles{incomplete: true}
	}

	return &otherFiles{inputs: others}
}

// probeOtherFiles is readOtherFiles without the sources, in order of name.
func probeOtherFiles(paths []string) ([]packageInput, error) {
	if len(paths) == 0 {
		return nil, nil
	}

	dir := filepath.Dir(paths[0])

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	linted := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		linted[filepath.Base(path)] = struct{}{}
	}

	var others []string

	for _, entry := range entries {
		name := entry.Name()

		// The go command ignores names that start with a dot or an underscore.
		if _, ok := linted[name]; ok || entry.IsDir() || name[0] == '.' || name[0] == '_' {
			continue
		}

		if strings.HasSuffix(name, ".go") || isAssembly(name) {
			others = append(others, filepath.Join(dir, name))
		}
	}

	return probePackageInputs(others)
}

func isAssembly(name string) bool { return strings.HasSuffix(name, ".s") }

func importsUnsafe(file *ast.File) bool {
	return slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool {
		path, err := strconv.Unquote(spec.Path.Value)
		return err == nil && path == "unsafe"
	})
}
