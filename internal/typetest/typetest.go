// Package typetest checks the types of Go code in tests.
package typetest

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// Package is one of the standard library, with the files that the go command builds here.
type Package struct {
	ImportPath, Dir, Export string
	GoFiles                 []string
	DepOnly                 bool // only another one needs it
}

// Library has packages of the standard library, and those that they import. Several tests can use it at once.
type Library struct {
	Packages map[string]Package

	mu       sync.Mutex
	compiled types.Importer
}

// Load returns the packages at paths. Those that do not exist have nothing in them. A test without the go
// command is skipped.
func Load(tb testing.TB, paths ...string) *Library {
	tb.Helper()

	args := []string{"list", "-e", "-export", "-deps", "-json=ImportPath,Dir,Export,GoFiles,DepOnly"}
	cmd := exec.Command("go", append(args, paths...)...)

	out, err := cmd.StdoutPipe()
	if err != nil {
		tb.Fatal(err)
	}

	if err := cmd.Start(); err != nil {
		tb.Skipf("no go command: %v", err)
	}

	l := &Library{Packages: map[string]Package{}}

	for list := json.NewDecoder(out); ; {
		var p Package
		if err := list.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			tb.Fatal(err)
		}

		l.Packages[p.ImportPath] = p
	}

	if err := cmd.Wait(); err != nil {
		tb.Skipf("go list: %v", err)
	}

	l.compiled = importer.ForCompiler(token.NewFileSet(), "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(l.find(path).Export)
	})

	return l
}

// Paths returns the packages that Load was asked for and that have files, sorted.
func (l *Library) Paths() (all []string) {
	for path, p := range l.Packages {
		if !p.DepOnly && len(p.GoFiles) > 0 {
			all = append(all, path)
		}
	}

	slices.Sort(all)

	return all
}

func (l *Library) find(path string) Package {
	if p, ok := l.Packages[path]; ok {
		return p
	}

	return l.Packages["vendor/"+path]
}

// Import returns a package. One that Load did not get has nothing in it, and the name that the rules take it to have.
func (l *Library) Import(name string) (*types.Package, error) {
	if name == "unsafe" || l.find(name).Export != "" {
		l.mu.Lock()
		defer l.mu.Unlock()

		return l.compiled.Import(name)
	}

	spec := &ast.ImportSpec{Path: &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(name)}}
	empty := types.NewPackage(name, rules.ImportName(spec))
	empty.MarkComplete()

	return empty, nil
}

// Sources returns the text of the files of a package, by name.
func (l *Library) Sources(tb testing.TB, path string) map[string]string {
	tb.Helper()

	src := map[string]string{}

	for _, name := range l.Packages[path].GoFiles {
		text, err := os.ReadFile(filepath.Join(l.Packages[path].Dir, name))
		if err != nil {
			tb.Fatal(err)
		}

		src[name] = string(text)
	}

	return src
}

// Check checks the types of some files, by the packages that they say they are of, and returns those. Every
// error goes to report.
func (l *Library) Check(
	fset *token.FileSet, files []*ast.File, info *types.Info, report func(types.Error),
) []*types.Package {
	config := types.Config{
		Importer: l, FakeImportC: true, Error: func(err error) { report(err.(types.Error)) },
	}

	byName := map[string][]*ast.File{}

	for _, file := range files {
		byName[file.Name.Name] = append(byName[file.Name.Name], file)
	}

	var found []*types.Package

	for name, files := range byName {
		pkg, _ := config.Check(name, fset, files, info)
		found = append(found, pkg)
	}

	return found
}

// Describe returns the messages of the errors in the types of some files, by name, and what they export, both
// sorted.
func (l *Library) Describe(src map[string]string) (problems, exported []string) {
	var files []*ast.File

	fset := token.NewFileSet()

	for _, name := range slices.Sorted(maps.Keys(src)) {
		file, err := parser.ParseFile(fset, name, src[name], parser.SkipObjectResolution)
		if err != nil {
			return []string{err.Error()}, nil
		}

		files = append(files, file)
	}

	for _, pkg := range l.Check(fset, files, nil, func(err types.Error) { problems = append(problems, err.Msg) }) {
		for _, name := range pkg.Scope().Names() {
			if ast.IsExported(name) {
				exported = append(exported, describe(pkg.Scope().Lookup(name)))
			}
		}
	}

	slices.Sort(problems)
	slices.Sort(exported)

	return problems, exported
}

var otherNames = strings.NewReplacer("byte", "uint8", "rune", "int32", "interface{}", "any")

// describe returns the type of an object, with the methods and the fields of a type.
func describe(object types.Object) string {
	text := types.ObjectString(object, nil)

	if named, ok := object.Type().(*types.Named); ok {
		for method := range named.Methods() {
			if method.Exported() {
				text += "; " + types.ObjectString(method, nil)
			}
		}
	}

	return otherNames.Replace(text)
}
