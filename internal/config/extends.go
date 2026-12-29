package config

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/rules"
)

// layer is a config file on top of those that were read before it. Several files can extend it, so nothing changes it.
type layer struct {
	*decoder

	under *layer // nil for the defaults
	// cfg is what the files up to this one say, but for its rules and its lists, which are only those of this one.
	cfg rules.Config
	// alone is set for a file that says nothing but the only one that it extends.
	alone bool

	// What it comes to, once something asks: the files on top of it, by path, its rules on top of those before
	// them, for a preset, the config that it is, whether that has a file from a folder which is not above, and
	// what else is wrong when the code is not in its folder.
	over      map[string]*layer
	preset    string
	set       rules.RuleSet
	final     *rules.Config
	hasApart  bool
	elsewhere []exception.Problem
}

// Reader reads the configs of a run, each file once.
type Reader struct {
	wd       string
	defaults *layer
	lines    bool     // whether to keep where the keys are
	chain    []string // the files being read, each of which extends the next one
}

// NewReader returns a reader that has read nothing yet.
func NewReader() *Reader {
	wd, _ := os.Getwd()
	return &Reader{wd: wd, defaults: &layer{cfg: *defaults()}}
}

// layers returns a config file, whose text is data, on top of what it extends and of the defaults.
func (r *Reader) layers(file string, data []byte) *layer {
	if !filepath.IsAbs(file) {
		file = filepath.Join(r.wd, file)
	}

	return r.read(r.defaults, filepath.Clean(file), data)
}

func (r *Reader) read(under *layer, file string, data []byte) *layer {
	r.chain = append(r.chain, file)
	l := &layer{decoder: &decoder{wd: r.wd, file: file, dir: filepath.Dir(file), data: data}}
	put(&under.over, file, l)

	if r.lines {
		l.lines = Lines{}
	}

	l.prepare()

	var files []base

	files, l.alone = bases(l.data)
	for _, base := range files {
		under = r.extend(under, l.decoder, base)
	}

	l.under, l.cfg = under, under.cfg
	l.cfg.Schema, l.cfg.Linter.Rules, l.cfg.Linter.Overrides, l.cfg.Files.Exclude = "", nil, nil, nil
	l.key = nil
	l.decoder.read(&l.cfg)
	l.cfg.Extends = nil
	l.dropBlocks()
	r.chain = r.chain[:len(r.chain)-1]

	return l
}

// dropBlocks leaves out the blocks that the file turns off, so that they stay as they were before it.
func (l *layer) dropBlocks() {
	under := l.under.cfg

	if l.cfg.Files.Off {
		l.cfg.Files = under.Files
		l.cfg.Files.Exclude = nil
		l.lines.drop("files")
	}

	if l.cfg.Issues.Off {
		l.cfg.Issues = under.Issues
		l.lines.drop("issues")
	}

	if l.cfg.Git.Off {
		l.cfg.Git = under.Git
		l.lines.drop("git")
	}
}

// extend reads a file that the last one of the chain extends, on top of a layer. What is wrong with its name goes
// to d, which has the last one.
func (r *Reader) extend(under *layer, d *decoder, base base) *layer {
	file := filepath.FromSlash(base.name)
	if !filepath.IsAbs(file) {
		file = filepath.Join(d.dir, file)
	}

	report := func(suggestion, format string, args ...any) {
		if suggestion != "" {
			format, args = format+"; did you mean %q?", append(args, suggestion)
		}

		d.key = append(d.key[:0], base.key)
		d.report(base.start, suggestion, base.key+": "+format, args...)
	}

	switch file = filepath.Clean(file); {
	case base.name == "":
		report("", "the path is empty")
		return under
	case strings.Contains(base.name, "://"):
		report("", "%q is a URL, and a config can only extend files", base.name)
		return under
	case slices.Contains(r.chain, file):
		circle := []string{Relative(r.wd, d.file)}
		for i := len(r.chain) - 1; r.chain[i] != file; i-- {
			circle = append(circle, Relative(r.wd, r.chain[i-1]))
		}

		slices.Reverse(circle)
		report("", "the files extend each other in a circle: %s", strings.Join(append(circle, circle[0]), " → "))

		return under
	case under.over[file] != nil:
		return under.over[file]
	}

	err := CheckFormat(file)
	if err == nil {
		var data []byte
		if data, err = readfile.File(file); err == nil {
			return r.read(under, file, data)
		}
	}

	switch info, missing := os.Stat(file); {
	case errors.Is(missing, fs.ErrNotExist):
		report(d.meant(base.name), "there is no file %q", base.name)
	case missing == nil && info.IsDir():
		report(d.meant(base.name), "%q is a folder", base.name)
	case missing == nil && CheckFormat(file) != nil:
		report("", "%q is not a .json or .jsonc file", base.name)
	default:
		report("", "could not read %q: %v", base.name, errors.Unwrap(cmp.Or(missing, err)))
	}

	return under
}

// meant returns the config that the name of something else most likely stands for, or "".
func (d *decoder) meant(name string) string {
	for _, other := range []string{
		path.Join(name, jsonName), path.Join(name, jsoncName),
		name + ".json", name + ".jsonc", name + "c", strings.TrimSuffix(name, "c"),
	} {
		if there, _ := Exists(filepath.Join(d.dir, filepath.FromSlash(other))); there {
			return other
		}
	}

	// It is easy to be wrong about how many folders up it is.
	above, _ := Above(d.dir)
	if above, err := filepath.Rel(d.dir, above); err == nil && filepath.Base(above) == path.Base(name) {
		return filepath.ToSlash(above)
	}

	return ""
}

// Relative returns the path of a file as someone in a folder sees it, such as ../../serenity.json, or all of it
// when that is shorter.
func Relative(folder, file string) string {
	if rel, err := filepath.Rel(folder, file); err == nil && len(rel) < len(file) {
		file = rel
	}

	return filepath.ToSlash(file)
}

// files returns the layers from the first file to this one.
func (l *layer) files() []*layer {
	if l.under == nil {
		return nil
	}

	return append(l.under.files(), l)
}

// config returns what the files say together, or an error with all that is wrong with them. lines gets where the keys
// are, unless it is nil.
func (l *layer) config(lines Lines) (*rules.Config, error) {
	var (
		files = l.files()
		cfg   = l.cfg
		apart = make([]bool, len(files)) // those that are not in a folder above
	)

	cfg.Root, cfg.Files.Exclude, cfg.Linter.Overrides = l.dir, nil, nil

	for _, file := range files {
		if _, above := wayDown(file.dir, cfg.Root); above {
			cfg.Root = file.dir
		}
	}

	for i, file := range files {
		names, _ := wayDown(cfg.Root, file.dir)

		if _, above := wayDown(file.dir, l.dir); !above {
			names, apart[i], l.hasApart = nil, true, true // its patterns are for any folder
		}

		lines.add(file.lines, len(cfg.Files.Exclude), len(cfg.Linter.Overrides))

		cfg.Files.Exclude = append(cfg.Files.Exclude, under(names, file.cfg.Files.Exclude)...)

		for _, over := range file.cfg.Linter.Overrides {
			over.Files = under(names, over.Files)
			cfg.Linter.Overrides = append(cfg.Linter.Overrides, over)
		}
	}

	cfg.Linter.Rules = l.rules(cfg.Linter.Preset)

	var problems []exception.Problem

	for i, file := range files {
		for _, problem := range file.wrong(&cfg, files, apart[i]) {
			if !slices.Contains(problems, problem) { // two files can extend the same one
				problems = append(problems, problem)
			}
		}
	}

	if err := configError(problems); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// rules returns those of a preset with the ones of the files up to this one on top.
func (l *layer) rules(preset string) rules.RuleSet {
	if l.under == nil {
		return PresetRules(preset)
	}

	if l.set == nil || l.preset != preset {
		l.preset, l.set = preset, l.under.rules(preset).With(l.cfg.Linter.Rules)
	}

	return l.set
}

// wrong returns the problems of one of the files of a config. apart is set when it is not in a folder above that of
// the config.
func (l *layer) wrong(cfg *rules.Config, files []*layer, apart bool) []exception.Problem {
	problems := slices.Clone(l.problems)

	for name, problem := range l.idle {
		// Some part of the config has the setting, and the parts add up.
		chosen := slices.ContainsFunc(files, func(file *layer) bool { return file.chosen[name] })
		// Another file turns the rule off.
		off := l != files[len(files)-1] && cfg.Linter.Rules[name] != nil && bool(cfg.Linter.Rules[name].Off)

		if !chosen && !off {
			problems = append(problems, problem)
		}
	}

	if apart {
		if l.elsewhere == nil {
			d := decoder{wd: l.wd, file: l.file, data: l.data, apart: true, problems: []exception.Problem{}}
			d.read(new(rules.Config))
			l.elsewhere = d.problems
		}

		problems = append(problems, l.elsewhere...)
	}

	slices.SortStableFunc(problems, func(a, b exception.Problem) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column))
	})

	return problems
}

// wayDown returns the names of the folders on the way from one to another, and whether that is the same one or
// below it.
func wayDown(from, to string) (names []string, below bool) {
	rel, err := filepath.Rel(from, to)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, false
	}

	if rel != "." {
		names = strings.Split(filepath.ToSlash(rel), "/")
	}

	return names, true
}

// under returns patterns as a folder above that of their config has them, given the names on the way from there.
func under(folder, patterns []string) []string {
	if len(folder) == 0 {
		return patterns
	}

	there := make([]string, len(patterns))
	for i, pattern := range patterns {
		there[i] = rules.CompileGlob(pattern).Under(folder).String()
	}

	return there
}

// For returns the config that says in a folder what cfg says there, without its patterns about other folders.
func For(folder string, cfg rules.Config) *rules.Config {
	names, _ := wayDown(cfg.Root, folder)
	if len(names) == 0 {
		return &cfg
	}

	inside := func(patterns []string) (there []string) {
		for _, g := range rules.Globs(nil).Add(0, patterns...).Enter(names...) {
			there = append(there, g.String())
		}

		return there
	}

	overrides := cfg.Linter.Overrides
	cfg.Root, cfg.Files.Exclude, cfg.Linter.Overrides = folder, inside(cfg.Files.Exclude), nil

	for _, over := range overrides {
		if over.Files = inside(over.Files); over.Files != nil {
			cfg.Linter.Overrides = append(cfg.Linter.Overrides, over)
		}
	}

	return &cfg
}

// Position is where a config file has something.
type Position struct {
	File string // its absolute path
	Line int
	Glob string // the pattern that is there, or ""
}

// Lines has the position of each key of a config, such as linter.rules.max-params, and of each item of its lists,
// such as files.exclude[0].
type Lines map[string]Position

// add takes over the positions of a file, whose lists go after those of the files before it.
func (l Lines) add(file Lines, excluded, overrides int) {
	for key, position := range file {
		for list, before := range map[string]int{"files.exclude[": excluded, "linter.overrides[": overrides} {
			if item, ok := strings.CutPrefix(key, list); ok {
				index, rest, _ := strings.Cut(item, "]")
				i, _ := strconv.Atoi(index)
				key = list + strconv.Itoa(before+i) + "]" + rest
			}
		}

		l[key] = position
	}
}

// drop forgets the positions of what is in a block.
func (l Lines) drop(block string) {
	for key := range l {
		if strings.HasPrefix(key, block+".") {
			delete(l, key)
		}
	}
}
