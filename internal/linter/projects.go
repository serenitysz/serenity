package linter

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

// project is a config of the run, and what comes from it alone.
type project struct {
	config *rules.Config
	// top is the folder that the patterns of the config are relative to.
	top place
	// active returns the rules for every file, which only a package that the cache does not have needs.
	active func() *ActiveRules
	// anyConst is whether use-const checks some file: the others of its package need the facts too.
	anyConst bool
	// lintGenerated lints generated files instead of skipping them.
	lintGenerated bool
	maxFileSize   int64       // 0 means no limit
	cache         *cacheStore // nil without one
}

// place is a folder as the closest config sees it.
type place struct {
	*project
	exclude   rules.Globs // files.exclude
	overrides rules.Globs // the files of linter.overrides
	// file is the path of the config, or "" for the one that New got.
	file string
}

// badFolder is why nothing in a folder can be checked: what is wrong with its config, or that it cannot be read.
type badFolder struct {
	folder   string
	problems []exception.Problem
	hint     string
}

// located is what placeOf found.
type located struct {
	place
	bad *badFolder
}

// projectOf returns the project of a config, the same one each time.
func (l *Linter) projectOf(cfg *rules.Config) *project {
	if i := slices.IndexFunc(l.projects, func(p *project) bool { return p.config == cfg }); i >= 0 {
		return l.projects[i]
	}

	set := cfg.Linter.Rules
	p := &project{
		config:        cfg,
		active:        sync.OnceValue(func() *ActiveRules { return newActiveRules(set, len(cfg.Linter.Overrides)) }),
		anyConst:      set.On(constRule),
		lintGenerated: cfg.Files.Generated == rules.GeneratedLint,
		maxFileSize:   cfg.Files.MaxSize,
		cache:         l.cacheOf(cfg),
	}

	if l.maxFileSize != nil {
		p.maxFileSize = *l.maxFileSize
	}

	p.top.project = p

	for i, pattern := range cfg.Files.Exclude {
		p.top.exclude = p.top.exclude.Add(i, pattern)
	}

	for i, over := range cfg.Linter.Overrides {
		if !over.Off {
			p.top.overrides = p.top.overrides.Add(i, over.Files...)
			p.anyConst = p.anyConst || over.Rules.On(constRule)
		}
	}

	l.projects = append(l.projects, p)

	return p
}

// placeOf returns the place of a folder in the project.
func (p *project) placeOf(dir string) place {
	names := strings.Split(rules.RelPath(p.config.Root, dir), "/")
	if names[0] == "." {
		names = nil
	}

	return p.top.enter(names...)
}

// enter returns the place of a folder below, given the names on the way to it.
func (p place) enter(names ...string) place {
	p.exclude, p.overrides = p.exclude.Enter(names...), p.overrides.Enter(names...)
	return p
}

// below returns the place of a folder in this one, as long as it has no config of its own.
func (p place) below(dir string) place {
	if root := p.config.Root; len(dir) == len(root) && rules.RelPath(root, dir) == "." {
		p.exclude, p.overrides = p.top.exclude, p.top.overrides // the way there came from above it
		return p
	}

	return p.enter(filepath.Base(dir))
}

// placeOf returns the place of a folder that no walk led to. Below the current one it is what a walk from there
// comes to. Another one is as if the run were there.
func (l *Linter) placeOf(dir string) (here place, bad *badFolder) {
	if l.configs == nil || dir == l.folder {
		return l.main.placeOf(dir), nil
	}

	if known, ok := l.places[dir]; ok {
		return known.place, known.bad
	}

	if !isWithin(dir, l.folder) {
		file, err := config.Scan(dir)
		here, bad = l.withConfig(dir, l.main.placeOf(dir), file, err)
	} else if here, bad = l.placeOf(filepath.Dir(dir)); bad == nil {
		if here = here.below(dir); !here.exclude.Cover() {
			file, err := config.InDir(dir)
			here, bad = l.withConfig(dir, here, file, err)
		}
	}

	if l.places == nil {
		l.places = map[string]located{}
	}

	l.places[dir] = located{here, bad}

	return here, bad
}

// withConfig returns the place that a folder is for the config in a file, or here, the place that it is without one,
// when there is no file. err is what went wrong when something looked for it.
func (l *Linter) withConfig(dir string, here place, file string, err error) (place, *badFolder) {
	if file == "" && err == nil {
		return here, nil
	}

	var cfg *rules.Config
	if err == nil {
		cfg, err = l.configs.Read(file)
	}

	if err != nil {
		return place{}, newBadConfig(file, err)
	}

	if cfg != here.config {
		here = l.projectOf(cfg).placeOf(dir)
	}

	here.file = file

	return here, nil
}

func newBadConfig(file string, err error) *badFolder {
	bad := &badFolder{folder: filepath.Dir(file), problems: exception.Problems(err), hint: exception.Hint(err)}

	if bad.problems == nil { // it is about the whole file
		wd, _ := os.Getwd()
		folder := bad.folder + string(filepath.Separator)
		quoted := strconv.Quote(folder) // which has two backslashes for each one of a path of Windows
		message := strings.NewReplacer(quoted[:len(quoted)-1], `"`, folder, "").Replace(exception.Message(err))

		if bad.hint != "" {
			message, bad.hint = message+"; "+bad.hint, ""
		}

		bad.problems = []exception.Problem{{Path: config.Relative(wd, file), Line: 1, Column: 1, Message: message}}
	}

	return bad
}

func unreadableFolder(dir string, err error) *badFolder {
	wd, _ := os.Getwd()
	message := "could not read the folder: " + errors.Unwrap(err).Error()

	return &badFolder{
		folder: dir, problems: []exception.Problem{{Path: config.Relative(wd, dir), Message: message}},
		hint: "to leave a folder out for good, add it to files.exclude",
	}
}

// unchecked returns the error of a run that left folders out, or nil without any. Several configs can have the same
// problem, in a file that they all extend.
func unchecked(all []*badFolder) error {
	var (
		wd, _    = os.Getwd()
		folders  []string
		problems []exception.Problem
		hint     string
	)

	for _, bad := range all {
		if folder := config.Relative(wd, bad.folder); !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}

		for _, problem := range bad.problems {
			if !slices.Contains(problems, problem) {
				problems = append(problems, problem)
			}
		}

		hint = cmp.Or(hint, bad.hint)
	}

	return exception.WithHint(exception.Unchecked(folders, problems), hint)
}

// rulesFor returns the rules for a file of the folder: those of every file, with each override that covers it on
// top.
func (p place) rulesFor(path string) *ActiveRules {
	active := p.active()
	for i := range p.overrides.Matching(filepath.Base(path)) {
		active = active.with(i, p.config.Linter.Overrides[i].Rules)
	}

	return active
}

// skips reports whether the config leaves out a file of the folder.
func (p place) skips(path string) bool {
	if len(p.exclude) > 0 {
		for range p.exclude.Matching(filepath.Base(path)) {
			return true
		}
	}

	return p.tooLarge(path)
}

func (p *project) tooLarge(path string) bool {
	if p.maxFileSize == 0 {
		return false
	}

	info, err := os.Stat(path)

	return err == nil && info.Size() > p.maxFileSize
}

// Settings are what a run does with a file.
type Settings struct {
	// Config is the path of the config that applies to the file, or "" for the one that New got.
	Config string
	Rules  rules.RuleSet
	// Overrides has the places in linter.overrides of those that cover the file.
	Overrides []int
	// SkippedBy is the key of the config that leaves the file out, such as files.exclude[0], or "".
	SkippedBy string
}

// Settings returns what a run does with the file at path. The error is about its config.
func (l *Linter) Settings(path string) (Settings, error) {
	here, bad := l.placeOf(filepath.Dir(path))
	if bad != nil {
		return Settings{}, unchecked([]*badFolder{bad})
	}

	name := filepath.Base(path)
	s := Settings{
		Config: here.file, Rules: here.rulesFor(path).set, Overrides: slices.Collect(here.overrides.Matching(name)),
	}

	switch excluded := slices.Collect(here.exclude.Matching(name)); {
	case bool(here.config.Linter.Off):
		s.SkippedBy = "linter.use"
	case excluded != nil:
		s.SkippedBy = "files.exclude[" + strconv.Itoa(excluded[0]) + "]"
	case here.tooLarge(path):
		s.SkippedBy = "files.maxSize"
	case !here.lintGenerated:
		if src, err := os.ReadFile(path); err == nil && isGenerated(src) {
			s.SkippedBy = "files.generated"
		}
	}

	return s, nil
}
