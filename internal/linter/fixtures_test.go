package linter

import (
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/typetest"
)

// The tests about all rules at once take their code from the golden folders, so they cover a new rule on the
// day that it gets one. They lint it in memory, which takes a tenth of the time.

// noFolder is where the files of such a package are. Without a folder, there are no others next to them.
const noFolder = "/no/such/folder"

// fixture is a golden folder.
type fixture struct {
	name string
	src  map[string]string
	cfg  *rules.Config
}

// fixtures returns the golden folders: those of the rules, each with only that rule on, and those of the
// engine.
func fixtures(tb testing.TB) []fixture {
	tb.Helper()

	var all []fixture

	configs := singleRuleConfigs(tb)
	for _, name := range slices.Sorted(maps.Keys(configs)) {
		all = append(all, fixture{name, readSources(tb, filepath.Join(goldenRules, name)), configs[name]})
	}

	for _, dir := range subdirs(tb, goldenEngine) {
		cfg, err := config.Read(filepath.Join(dir, "serenity.json"))
		if err != nil {
			tb.Fatal(err)
		}

		cfg.Cache.Off, cfg.Root = true, noFolder
		all = append(all, fixture{filepath.Base(dir), readSources(tb, dir), cfg})
	}

	return all
}

// everyRule returns a config with all the rules on.
func everyRule(tb testing.TB) *rules.Config {
	tb.Helper()

	cfg, err := config.Read("../../.github/ci/corpus.json")
	if err != nil {
		tb.Fatal(err)
	}

	cfg.Cache.Off, cfg.Root = true, noFolder

	return cfg
}

// inMemory returns a package with files that are not on the disk.
func inMemory(l *Linter, src map[string]string) *pkg {
	names := slices.Sorted(maps.Keys(src))
	paths, texts := make([]string, len(names)), make([][]byte, len(names))

	for i, name := range names {
		paths[i] = filepath.Join(noFolder, name)
		texts[i] = []byte(src[name])
	}

	return packageOf(l, paths, texts)
}

// sampled returns the items, or a few of them with the race detector: that takes ten times as long, and most of
// these tests lint one thing after the other.
func sampled[T any](items []T) (some []T) {
	const each = 8

	if !raceDetector {
		return items
	}

	for i := 0; i < len(items); i += each {
		some = append(some, items[i])
	}

	return some
}

// lint returns the issues of a package that is not on the disk.
func lint(tb testing.TB, l *Linter, src map[string]string) []rules.Issue {
	tb.Helper()

	return lintAll(tb, l, inMemory(l, src))
}

// sources returns the files of a package, by name.
func (p *pkg) sources() map[string]string {
	src := map[string]string{}
	for _, f := range p.files {
		src[filepath.Base(f.path)] = string(f.src)
	}

	return src
}

// realCode are the folders of the standard library whose code the tests lint too.
var realCode = []string{"compress", "context", "encoding", "mime", "regexp", "sync", "text"}

// packagesOfRealCode returns the paths of the packages in them.
func packagesOfRealCode(library *typetest.Library) []string {
	return slices.DeleteFunc(library.Paths(), func(path string) bool {
		top, _, _ := strings.Cut(path, "/")
		return !slices.Contains(realCode, top)
	})
}

var sharedLibrary struct {
	sync.Once
	*typetest.Library
}

// goldenLibrary returns the packages that the golden files import and those with the real code. All the tests share
// them, as the go command takes a while to list them.
func goldenLibrary(tb testing.TB) *typetest.Library {
	tb.Helper()

	sharedLibrary.Do(func() {
		paths := goldenImports(tb, fixtures(tb))
		for _, path := range realCode {
			paths = append(paths, path+"/...")
		}

		sharedLibrary.Library = typetest.Load(tb, paths...)
	})

	if sharedLibrary.Library == nil {
		tb.Skip("no go command")
	}

	return sharedLibrary.Library
}

// goldenImports returns the packages of the standard library that the golden files import.
func goldenImports(tb testing.TB, all []fixture) []string {
	tb.Helper()

	paths := map[string]bool{}

	for _, f := range all {
		for name, text := range f.src {
			file, err := parser.ParseFile(token.NewFileSet(), name, text, parser.ImportsOnly)
			if err != nil {
				continue
			}

			for _, spec := range file.Imports {
				if path := rules.ImportPath(spec); path != "C" && !strings.Contains(path, ".") {
					paths[path] = true
				}
			}
		}
	}

	return slices.Sorted(maps.Keys(paths))
}
