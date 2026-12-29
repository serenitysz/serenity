package linter

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/serenitysz/serenity/internal/rules"
)

// related is code whose issues depend on code of other files, or on the version of Go.
var related = []string{
	"", "// It is about nothing.\n", "var level = 3\n", "func get() int { return level }\n", "func set() { level = 4 }\n",
	"type box struct{ sync.Mutex }\n", "type box int\n", "func take(b box) { b.use() }\n", "func ask() any { return nil }\n",
	"func ask() bool { return true }\n", "func answer() bool { return ask() == true }\n", "func max(a int) int { return a }\n",
	"func count() { total := 0; total += 1; println(total) }\n",
	"// @serenity-ignore no-magic-numbers until 2027-03-02: a while\nfunc wait() int { return 42 }\n",
	"func add(n int) int {\n\tn += 1 // @serenity-ignore use-inc-dec, no-param-reassign until 2027-03-04: a bit longer\n\n\treturn n\n}\n",
	"func sub(n int) int { return n - 7 } // @serenity-ignore no-magic-numbers until 2027-03-03: soon\n",
}

const packageComment = "// Package sample has samples.\n"

// module is a module on the disk that changes at random, with the steps so far.
type module struct {
	t *testing.T
	*rand.Rand
	mixer *mixer
	// golden is a golden folder of more than one file: a rule that looks at the others has one.
	golden fixture
	dir    string
	cfg    *rules.Config
	target string // of the last run
	today  rules.Day
	steps  []string
}

const moduleName = "module" // of the folder, which some rules look at

// With the cache, a run says and writes what one without it does, whatever happened between the runs.
func TestCacheAgainstRunsWithoutIt(t *testing.T) {
	const steps = 60

	m := newMixer(t)
	folders := slices.DeleteFunc(fixtures(t), func(f fixture) bool { return len(f.src) == 1 })

	for _, seed := range seeds(*mixes / 40) {
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) {
			t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

			mod := &module{
				t: t, Rand: rand.New(rand.NewPCG(seed, 1)), mixer: m, golden: folders[int(seed)%len(folders)],
				dir: filepath.Join(t.TempDir(), moduleName), cfg: everyRule(t), today: rules.ParseDay("2027-03-01"),
			}
			mod.write("go.mod", "module example.com/sample\n\ngo 1.26\n")

			for range steps {
				mod.change()

				if mod.check(); t.Failed() {
					t.Logf("after %s", strings.Join(mod.steps, "\n\t"))
					return
				}
			}
		})
	}
}

// change does one of the things that happen to a module between two runs.
func (m *module) change() {
	files := slices.DeleteFunc(slices.Sorted(maps.Keys(m.files())), func(name string) bool { return name == "go.mod" })
	name := m.someName()

	switch n := m.IntN(23); {
	case len(files) < 3 || n < 3:
		m.write(name, m.mixer.file(m.Rand))
	case n < 6:
		text := []string{"", packageComment, packageComment + "\n"}[m.IntN(3)] + "package sample\n"
		for range 4 {
			text += "\n" + related[m.IntN(len(related))]
		}

		m.write(name, text)
	case n < 8:
		names := slices.Sorted(maps.Keys(m.golden.src))
		name := names[m.IntN(len(names))]
		m.write(name, m.golden.src[name])
	case n < 10: // what it had, at another time
		m.write(files[m.IntN(len(files))], "")
	case n < 12:
		m.steps = append(m.steps, "delete "+files[0])
		m.must(os.Remove(filepath.Join(m.dir, files[0])))
	case n < 14:
		from := files[m.IntN(len(files))]
		m.steps = append(m.steps, "rename "+from+" to "+name)
		m.must(os.MkdirAll(filepath.Dir(filepath.Join(m.dir, name)), 0o755))
		m.must(os.Rename(filepath.Join(m.dir, from), filepath.Join(m.dir, name)))
	case n < 16:
		m.write("go.mod", fmt.Sprintf("module example.com/sample\n\ngo 1.%d\n", 20+2*m.IntN(4)))
	case n < 18:
		m.cfg = everyRule(m.t)

		if off := rules.LintRules()[m.IntN(3)]; m.IntN(2) == 0 { // one of a few configs, so that they come back
			m.steps = append(m.steps, "config without "+off)
			m.cfg.Linter.Rules[off] = &rules.RuleConfig{Off: true}
		} else {
			m.steps = append(m.steps, "config without "+off+" in a/")
			m.cfg.Linter.Overrides = []rules.Override{{Files: []string{"a/**"}, Rules: rules.RuleSet{off: {Off: true}}}}
		}
	case n < 21: // mostly forward
		m.today = m.today + rules.Day(m.IntN(4)) - 1
		m.steps = append(m.steps, "it is "+m.today.String())
	default:
		m.steps = append(m.steps, "nothing")
	}
}

func (m *module) someName() string {
	names := []string{"a.go", "b.go", "c.go", "d_test.go", "e_windows.go"}
	return []string{"", "a/"}[m.IntN(2)] + names[m.IntN(len(names))]
}

// write changes a file. Without a text, the one that it has stays.
func (m *module) write(name, text string) {
	path := filepath.Join(m.dir, name)

	m.steps = append(m.steps, "write "+name)

	if text == "" {
		text = m.files()[name]
	}

	m.must(os.MkdirAll(filepath.Dir(path), 0o755))
	m.must(os.WriteFile(path, []byte(text), 0o600))
}

func (m *module) must(err error) {
	m.t.Helper()

	if err != nil {
		m.t.Fatal(err)
	}
}

// files returns the texts of the files of the module, by their path in it.
func (m *module) files() map[string]string { return filesIn(m.t, m.dir) }

func filesIn(t *testing.T, dir string) map[string]string {
	t.Helper()

	files := map[string]string{}

	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}

		if entry.IsDir() {
			return nil
		}

		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		files[filepath.ToSlash(strings.TrimPrefix(path, dir+string(filepath.Separator)))] = string(text)

		return nil
	})

	return files
}

// check compares a run over the module, or a part of it, with one without the cache over a copy.
func (m *module) check() {
	m.t.Helper()

	target, files, opts := m.target, slices.Sorted(maps.Keys(m.files())), Options{}

	switch m.IntN(8) {
	case 0:
		target = files[m.IntN(len(files))]
	case 1:
		target = filepath.Dir(files[m.IntN(len(files))])
	case 2:
		target = ""
	}

	if !slices.Contains(files, target) || target == "go.mod" {
		target = filepath.Dir(target)
	}

	if m.IntN(4) == 0 {
		opts = Options{Write: true, Unsafe: m.IntN(2) == 0}
	}

	m.target = target
	m.steps = append(m.steps, fmt.Sprintf("run over %q with %+v", target, opts))

	other := filepath.Join(m.t.TempDir(), moduleName)
	m.must(os.CopyFS(other, os.DirFS(m.dir)))

	want := m.run(other, target, opts, false)

	if got := m.run(m.dir, target, opts, true); got != want {
		m.t.Errorf("with the cache\n%s\nand without it\n%s", got, want)
	}

	if got, want := m.files(), filesIn(m.t, other); !maps.Equal(got, want) {
		m.t.Errorf("with the cache it writes\n%s\nand without it\n%s", got, want)
	}
}

// run returns what a run says, as text.
func (m *module) run(dir, target string, opts Options, cached bool) string {
	m.t.Helper()

	cfg := *m.cfg
	cfg.Root, cfg.Cache.Off = dir, rules.Off(!cached)

	l := New(&cfg, opts)
	l.Workers, l.today = 1+m.IntN(4), m.today

	if cached {
		l.main.cache.today = m.today
		// A file is old enough here when its clock has ticked since, as the test cannot wait for seconds.
		l.main.cache.settledBefore = time.Now().Add(-20 * time.Millisecond).UnixNano()
	}

	issues, err := l.ProcessPath(filepath.Join(dir, target))
	text := new(strings.Builder)
	fmt.Fprintf(text, "%d suppressed, error: %v\n", l.Suppressed(), err)

	for _, i := range issues {
		name, err := filepath.Rel(dir, i.Path)
		m.must(err)
		fmt.Fprintf(text, "%s:%d:%d-%d: %s %d %b %s\n",
			name, i.Line, i.Column, i.EndColumn, rules.GetRuleName(i.ID), i.Severity, i.Flags, rules.FormatMessage(i))
	}

	return strings.ReplaceAll(text.String(), dir, "")
}
