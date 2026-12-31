package linter

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

// linterIn returns a linter as serenity check has it in a folder.
func linterIn(t *testing.T, dir string, opts Options) *Linter {
	t.Helper()
	t.Chdir(dir)

	file, err := config.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	opts.Configs = config.NewReader()

	if file != "" {
		if cfg, err = opts.Configs.Read(file); err != nil {
			t.Fatal(err)
		}
	}

	return New(cfg, opts)
}

// tree is a project with configs in some of its folders.
type tree struct {
	*rand.Rand
	root          string
	dirs, sources []string // the folders and the Go files, from the root
}

// randomTree writes folders with Go files, modules and configs, which can extend those of the folders above.
func randomTree(t *testing.T, r *rand.Rand) tree {
	t.Helper()

	all, files := tree{Rand: r}, map[string]string{}

	var grow func(dir string, depth int, configs []string)

	grow = func(dir string, depth int, configs []string) {
		all.dirs = append(all.dirs, dir)

		for _, name := range []string{"x.go", "y.go"} {
			if r.IntN(3) > 0 {
				all.sources = append(all.sources, path.Join(dir, name))
				files[path.Join(dir, name)] = "package p // marked\n\nfunc A(a, b int) {}\nfunc B(a, b, c int) {}\n"
			}
		}

		if r.IntN(4) == 0 {
			files[path.Join(dir, "go.mod")] = "module m\n"
		}

		if r.IntN(5) > 2 {
			name := path.Join(dir, []string{"serenity.json", "serenity.jsonc"}[r.IntN(2)])
			files[name] = randomNestedConfig(t, r, dir, configs)
			configs = append(slices.Clone(configs), name)
		}

		for _, name := range []string{"a", "a-b", "b"} {
			if depth > 0 && r.IntN(5) > 1 {
				grow(path.Join(dir, name), depth-1, configs)
			}
		}
	}

	grow(".", 3, nil)
	all.root = writeFiles(t, files)

	for _, dir := range all.dirs {
		if err := os.MkdirAll(filepath.Join(all.root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	return all
}

func randomNestedConfig(t *testing.T, r *rand.Rand, dir string, above []string) string {
	t.Helper()

	patterns := []string{"a", "b", "/a", "/b", "**/a-b", "a/b", "/a/**", "x.go", "/b/x.go", "/a-b/*.go"}
	pattern := func() []string { return []string{patterns[r.IntN(len(patterns))]} }
	limits := []any{1, 2, 3, "off"}
	limit := func() map[string]any { return map[string]any{"max-params": limits[r.IntN(len(limits))]} }

	linter := map[string]any{"preset": "none", "rules": limit()}
	cfg := map[string]any{"linter": linter}

	if r.IntN(4) == 0 {
		cfg["cache"] = map[string]any{"use": false}
	}

	if r.IntN(3) == 0 {
		linter["overrides"] = []any{map[string]any{"files": pattern(), "rules": limit()}}
	}

	if r.IntN(2) == 0 {
		cfg["files"] = map[string]any{"exclude": pattern()}
	}

	if r.IntN(8) == 0 {
		linter["use"] = false
	}

	if dir != "." && r.IntN(10) == 0 {
		linter["a mistake"] = dir
	}

	if len(above) > 0 && r.IntN(2) == 0 {
		base, err := filepath.Rel(dir, above[r.IntN(len(above))])
		if err != nil {
			t.Fatal(err)
		}

		if cfg["extends"] = filepath.ToSlash(base); r.IntN(3) == 0 {
			delete(cfg, "linter")
			delete(cfg, "files")
			delete(cfg, "cache")
		}
	}

	text, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return string(text)
}

// simpleRun is what a run in a folder comes to, worked out in the simplest way: a run for each file, which knows only
// the config that is the closest one to it.
type simpleRun struct {
	t    *testing.T
	read map[string]*Linter // by the path of its config, nil for one with a mistake
	// files are those that no config leaves out. issues has those of each one whose config has the linter on, and
	// configs that config.
	files    []string
	issues   map[string][]string
	configs  map[string]string
	problems []exception.Problem
}

func newSimpleRun(t *testing.T, dir string) *simpleRun {
	t.Helper()

	file, err := config.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}

	s := &simpleRun{t: t, read: map[string]*Linter{}, issues: map[string][]string{}, configs: map[string]string{}}
	s.visit(dir, file)

	return s
}

// linter returns one that knows only the config in a file, or nil when that has a mistake.
func (s *simpleRun) linter(file string) *Linter {
	if l, ok := s.read[file]; ok {
		return l
	}

	cfg, err := config.Default(), error(nil)
	if file != "" {
		cfg, err = config.Read(file)
	}

	for _, problem := range exception.Problems(err) {
		if !slices.Contains(s.problems, problem) {
			s.problems = append(s.problems, problem)
		}
	}

	if s.read[file] = nil; err == nil {
		s.read[file] = New(cfg, Options{})
	}

	return s.read[file]
}

func (s *simpleRun) visit(dir, file string) {
	leavesOut := func(l *Linter) bool { return l.main.placeOf(dir).exclude.Cover() }
	if leavesOut(s.linter(file)) {
		return
	}

	if own, err := config.InDir(dir); err != nil {
		s.t.Fatal(err)
	} else if own != "" {
		file = own
	}

	l := s.linter(file)
	if l == nil || leavesOut(l) {
		return
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		s.t.Fatal(err)
	}

	for _, entry := range entries {
		name := filepath.Join(dir, entry.Name())

		switch {
		case entry.IsDir():
			s.visit(name, file)
		case strings.HasSuffix(name, ".go") && !l.main.placeOf(dir).skips(name):
			s.files = append(s.files, name)

			if l.main.config.Linter.Off {
				continue
			}

			issues, err := l.ProcessPath(name)
			if err != nil {
				s.t.Fatal(err)
			}

			s.issues[name], s.configs[name] = placesOf(issues), file
		}
	}
}

func placesOf(issues []rules.Issue) (lines []string) {
	for _, issue := range issues {
		lines = append(lines, fmt.Sprintf("%s:%d %s %s", issue.Path, issue.Line, rules.GetRuleName(issue.ID), rules.FormatMessage(issue)))
	}

	return lines
}

func problemLines(problems []exception.Problem) (lines []string) {
	for _, problem := range problems {
		lines = append(lines, problem.String())
	}

	slices.Sort(lines)

	return lines
}

// of returns the issues of all the files below the targets, in output order.
func (s *simpleRun) of(targets ...string) (issues []string) {
	for _, file := range slices.Sorted(maps.Keys(s.issues)) {
		if slices.ContainsFunc(targets, func(target string) bool { return isWithin(file, target) }) {
			issues = append(issues, s.issues[file]...)
		}
	}

	return issues
}

// Whatever the folders have, each file gets what a run with only the closest config to it finds, as long as the configs
// on the way there do not leave it out: with one worker or more, with the cache or without it, for all of a
// folder or for a part of it.
func TestClosestConfigOfRandomTrees(t *testing.T) {
	const trees = 200

	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	for seed := range uint64(trees) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			all := randomTree(t, rand.New(rand.NewPCG(seed, 30)))

			for range 3 {
				dir := filepath.Join(all.root, all.dirs[all.IntN(len(all.dirs))])

				if cfg, err := config.Scan(dir); err != nil || cfg != "" && !isRead(cfg) {
					continue // a run there only says what is wrong
				}

				t.Chdir(dir)

				want := newSimpleRun(t, dir)
				checkRunIn(t, dir, want, all.IntN(len(want.of(dir))+1))
				all.checkTargets(t, dir, want)
			}
		})
	}
}

func isRead(file string) bool {
	_, err := config.Read(file)
	return err == nil
}

func checkRunIn(t *testing.T, dir string, want *simpleRun, limit int) {
	t.Helper()

	all := want.of(dir)

	for _, workers := range []int{1, 4} {
		l := linterIn(t, dir, Options{})
		l.Workers = workers

		for range 2 { // the second time with the cache of the first
			issues, err := l.collect(dir)
			if got := placesOf(issues); !slices.Equal(got, all) {
				t.Fatalf("%d workers in %s: got\n%s\nwant\n%s", workers, dir, strings.Join(got, "\n"), strings.Join(all, "\n"))
			}

			if got, want := problemLines(exception.Problems(err)), problemLines(want.problems); !slices.Equal(got, want) {
				t.Fatalf("in %s: got the problems %q, want %q", dir, got, want)
			}
		}
	}

	l := linterIn(t, dir, Options{MaxIssues: limit})

	if issues, _ := l.collect(dir); limit > 0 && !slices.Equal(placesOf(issues), all[:limit]) {
		t.Fatalf("the first %d in %s: got\n%s\nof\n%s", limit, dir, strings.Join(placesOf(issues), "\n"), strings.Join(all, "\n"))
	}

	files, _ := linterIn(t, dir, Options{}).FilesWith([]string{dir}, func(src []byte) bool {
		return bytes.Contains(src, []byte("// marked"))
	})
	names := []string{}

	for _, file := range files {
		names = append(names, file.Path)
	}

	if want := slices.Sorted(slices.Values(want.files)); !slices.Equal(names, want) {
		t.Fatalf("the files in %s: got %q, want %q", dir, names, want)
	}
}

// checkTargets checks a part of what is in a folder, which gives the same as in the run for all of it, and what is in
// others, which gives the same as in a run there.
func (tr tree) checkTargets(t *testing.T, dir string, here *simpleRun) {
	t.Helper()

	for range 8 {
		paths := slices.Concat(tr.dirs, tr.sources)
		target := filepath.Join(tr.root, paths[tr.IntN(len(paths))])
		folder := target

		if strings.HasSuffix(target, ".go") {
			folder = filepath.Dir(target)
		}

		want := here

		if !isWithin(folder, dir) {
			if cfg, err := config.Scan(folder); err != nil || cfg != "" && !isRead(cfg) {
				continue
			} else if want = newSimpleRun(t, folder); cfg == "" { // then it has the config of the current folder
				want.issues, want.configs = map[string][]string{}, map[string]string{}
				cfg, _ = config.Scan(dir)
				want.visit(folder, cfg)
			}
		}

		l := linterIn(t, dir, Options{})

		issues, _ := l.collect(target)
		if got, want := placesOf(issues), want.of(target); !slices.Equal(got, want) {
			t.Fatalf("%s from %s: got\n%s\nwant\n%s", target, dir, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}

		if folder != target {
			checkSettings(t, l, target, want)
		}
	}
}

func checkSettings(t *testing.T, l *Linter, file string, want *simpleRun) {
	t.Helper()

	settings, err := l.Settings(file)
	name, checked := want.configs[file]

	if own := cmpConfig(l, settings.Config); err != nil && checked || checked != (err == nil && settings.SkippedBy == "") || checked && own != name {
		t.Fatalf("%s: got %+v and %v, want the config %q, checked: %v", file, settings, err, name, checked)
	}
}

// cmpConfig returns the path of a config that Settings names, which is "" for the one of the folder where the run is.
func cmpConfig(l *Linter, name string) string {
	if name == "" {
		name, _ = config.Scan(l.folder)
	}

	return name
}

// The message of a config with something wrong names the files in its folder without the way there, however it has
// their paths.
func TestNewBadConfig(t *testing.T) {
	t.Parallel()

	for _, folder := range []string{filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), `a "b\c`, "é\n")} {
		file, other := filepath.Join(folder, "serenity.json"), filepath.Join(folder, "x.json")

		for want, err := range map[string]error{
			`found both "x.json" and "serenity.json"; keep one`: exception.WithHint(exception.ConfigError("found both %q and %q", other, file), "keep one"),
			`could not read "serenity.json": open serenity.json: no`: exception.ConfigError("could not read %q: %w",
				file, &os.PathError{Op: "open", Path: file, Err: errors.New("no")}),
		} {
			bad := newBadConfig(file, err)
			if len(bad.problems) != 1 || bad.problems[0].Message != want || bad.hint != "" || bad.folder != folder {
				t.Errorf("got %+v, want %q", bad, want)
			}
		}
	}
}
