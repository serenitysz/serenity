package linter

import (
	"go/ast"
	"os"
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

// folder is a directory with what it has, which is nil when nobody read it yet.
type folder struct {
	path    string
	entries []os.DirEntry
}

// othersOf returns the files in the folder of p that are not in it, which it reads once.
func (l *Linter) othersOf(p *pkg) *otherFiles {
	p.readingOthers.Do(func() { p.others = l.readOtherFiles(p) })
	return p.others
}

func (l *Linter) readOtherFiles(p *pkg) *otherFiles {
	in := folder{filepath.Dir(p.files[0].path), p.job.entries}

	others, err := probeOtherFiles(l.changes, p.texts, in, func(name string) bool {
		_, found := slices.BinarySearchFunc(p.files, name, func(f *file, name string) int {
			return strings.Compare(filepath.Base(f.path), name)
		})

		return found
	})
	if err != nil || loadPackageSources(others) != nil {
		return &otherFiles{incomplete: true}
	}

	return &otherFiles{inputs: others}
}

// probeOtherFiles returns the files of a folder that are not linted, as set has them, without the text
// of those on the disk, which come last and in order of name. Those of texts have these instead, or are
// not there.
func probeOtherFiles(
	set *changes.Set, texts map[string][]byte, in folder, linted func(name string) bool,
) ([]packageInput, error) {
	if in.entries == nil {
		entries, err := set.ReadDir(in.path)
		if err != nil {
			return nil, err
		}

		in.entries = entries
	}

	var (
		read   []packageInput
		others []string
	)

	for path, text := range texts {
		if name := filepath.Base(path); text != nil && !ignoredByGo(name) && !linted(name) {
			read = append(read, packageInput{Path: path, Src: text})
		}
	}

	for _, entry := range in.entries {
		name := entry.Name()
		if ignoredByGo(name) || !strings.HasSuffix(name, ".go") && !isAssembly(name) || linted(name) {
			continue
		}

		if !isText(in.path, entry) {
			continue
		}

		path := filepath.Join(in.path, name)
		if _, had := texts[path]; had {
			continue // what it has now does not count
		}

		if text := set.Text(path); text != nil {
			read = append(read, packageInput{Path: path, Src: text})
		} else {
			others = append(others, path)
		}
	}

	return probePackageInputs(read, others)
}

func isAssembly(name string) bool { return strings.HasSuffix(name, ".s") }

func importsUnsafe(file *ast.File) bool {
	return slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool {
		path, err := strconv.Unquote(spec.Path.Value)
		return err == nil && path == "unsafe"
	})
}
