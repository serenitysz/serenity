package linter

import (
	"go/ast"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/changes"
)

// otherFiles holds the files next to a package's that the run does not lint: the rest of the
// package when the target is one file, the ones that the config excludes or that are over the
// size limit, and assembly, which can change a variable too.
type otherFiles struct {
	inputs []packageInput
	// incomplete is set when one of them could not be read.
	incomplete bool
}

// readOtherFiles reads the files in the directory of paths that are not in it, as set has them.
func readOtherFiles(set *changes.Set, paths []string) *otherFiles {
	others, err := probeOtherFiles(set, paths)
	if err != nil || loadPackageSources(others) != nil {
		return &otherFiles{incomplete: true}
	}

	return &otherFiles{inputs: others}
}

// probeOtherFiles is readOtherFiles without the sources, in order of name. Only what is staged and not
// on the disk has its source, and comes first.
func probeOtherFiles(set *changes.Set, paths []string) ([]packageInput, error) {
	if len(paths) == 0 {
		return nil, nil
	}

	dir := filepath.Dir(paths[0])

	entries, err := set.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	linted := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		linted[filepath.Base(path)] = struct{}{}
	}

	var (
		staged []packageInput
		others []string
	)

	for _, entry := range entries {
		name := entry.Name()

		// The go command ignores names that start with a dot or an underscore.
		if _, ok := linted[name]; ok || entry.IsDir() || name[0] == '.' || name[0] == '_' {
			continue
		}

		path := filepath.Join(dir, name)
		if text := set.Text(path); text != nil {
			staged = append(staged, packageInput{Path: path, Src: text})
		} else if strings.HasSuffix(name, ".go") || isAssembly(name) {
			others = append(others, path)
		}
	}

	inputs, err := probePackageInputs(others)

	return append(staged, inputs...), err
}

func isAssembly(name string) bool { return strings.HasSuffix(name, ".s") }

func importsUnsafe(file *ast.File) bool {
	return slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool {
		path, err := strconv.Unquote(spec.Path.Value)
		return err == nil && path == "unsafe"
	})
}
