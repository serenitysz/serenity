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

// readOtherFiles reads the files in the directory of paths that are not in it, as set has them. Those of
// texts have these instead, or are not there.
func readOtherFiles(set *changes.Set, texts map[string][]byte, paths []string) *otherFiles {
	others, err := probeOtherFiles(set, texts, paths)
	if err != nil || loadPackageSources(others) != nil {
		return &otherFiles{incomplete: true}
	}

	return &otherFiles{inputs: others}
}

// probeOtherFiles is readOtherFiles without the sources of what is on the disk, which comes last and in
// order of name.
func probeOtherFiles(set *changes.Set, texts map[string][]byte, paths []string) ([]packageInput, error) {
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
		read   []packageInput
		others []string
	)

	for path, text := range texts {
		name := filepath.Base(path)
		if _, ok := linted[name]; !ok && text != nil && !ignoredByGo(name) {
			read = append(read, packageInput{Path: path, Src: text})
		}

		linted[name] = struct{}{} // what it has now does not count
	}

	for _, entry := range entries {
		name := entry.Name()
		if _, ok := linted[name]; ok || entry.IsDir() || ignoredByGo(name) {
			continue
		}

		path := filepath.Join(dir, name)
		if text := set.Text(path); text != nil {
			read = append(read, packageInput{Path: path, Src: text})
		} else if strings.HasSuffix(name, ".go") || isAssembly(name) {
			others = append(others, path)
		}
	}

	inputs, err := probePackageInputs(others)

	return append(read, inputs...), err
}

func isAssembly(name string) bool { return strings.HasSuffix(name, ".s") }

func importsUnsafe(file *ast.File) bool {
	return slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool {
		path, err := strconv.Unquote(spec.Path.Value)
		return err == nil && path == "unsafe"
	})
}
