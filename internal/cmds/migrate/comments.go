package migrate

import (
	"errors"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/parallel"
	"github.com/serenitysz/serenity/internal/rules"
)

// comments says what came of those that hide issues from the other linter.
type comments struct {
	// Total is how many hide something that Serenity finds too, and Files how many files have them.
	// Written says that Serenity has its own instead now.
	Total   int  `json:"total"`
	Files   int  `json:"files"`
	Written bool `json:"written"`
	// Left has the others that are for a rule that is on here.
	Left []left `json:"left"`
}

// left is a comment that stays as it is: Serenity finds nothing there, or it finds Rules but no comment
// of its own hides exactly the same.
type left struct {
	Path  string   `json:"path"`
	Line  int      `json:"line"`
	Text  string   `json:"text"`
	Rules []string `json:"rules,omitempty"`
}

// matches returns the rules whose comments count: those that the config comes from. When only the
// comments are left, the other linter may not have some of them any more, and then any that can come to
// one here does.
func (r *report) matches() []match {
	if r.Config != nil {
		return r.Rules
	}

	known := slices.Concat(r.Rules, r.Similar)
	all := slices.Clone(known)

	for _, name := range rules.LintRules() {
		if slices.ContainsFunc(known, func(m match) bool { return m.Rule == name }) {
			continue
		}

		for _, from := range slices.Concat(rules.RuleNamed(name).Same, rules.RuleNamed(name).Similar) {
			all = append(all, match{From: from, Rule: name})
		}
	}

	return all
}

// names has the rules here for what a comment of another linter can name, such as "nolint:funlen" and
// "revive:argument-limit". "nolint:" is for all linters.
type names struct {
	rules map[string][]string
	only  map[string]bool // those that no other rule has
}

// namesOf returns the names for the rules that a config has on. Revive alone does not read the comments
// of golangci-lint, which reads those of Revive.
func namesOf(cfg *rules.LinterConfig, matches []match, linterName string) names {
	n := names{map[string][]string{}, map[string]bool{}}
	add := func(rule string, keys ...string) {
		for _, key := range keys {
			if !slices.Contains(n.rules[key], rule) {
				n.rules[key] = append(n.rules[key], rule)
			}
		}
	}

	sets := ruleSets(cfg)

	for _, m := range matches {
		if !slices.ContainsFunc(sets, func(set rules.RuleSet) bool { return set.On(m.Rule) }) {
			continue
		}

		from, check, _ := strings.Cut(strings.ToLower(m.From), " ")

		if from == revive {
			add(m.Rule, "revive:"+check)
			n.only["revive:"+check] = true
		}

		if linterName == revive {
			continue
		}

		add(m.Rule, "nolint:", "nolint:"+from)
		n.only["nolint:"+from] = check == ""

		switch from { // the names that they had
		case "mnd":
			add(m.Rule, "nolint:gomnd")
		case "staticcheck":
			add(m.Rule, "nolint:stylecheck", "nolint:gosimple")
		}
	}

	return n
}

// replaceComments looks for the comments that hide issues from another linter in the files that a run
// with cfg checks. With write, those that hide what Serenity finds too become comments of Serenity.
func replaceComments(cfg *rules.Config, matches []match, linterName string, write bool) (*comments, error) {
	out := &comments{Written: write, Left: []left{}}
	if cfg.Linter.Off {
		return out, nil
	}

	dir, err := os.Getwd()
	if err != nil {
		return nil, exception.InternalError("could not determine the current working directory: %w", err)
	}

	cfg.Cache.Off = true // few files are checked, and then they change
	l := linter.New(cfg, linter.Options{MaxFileSize: cfg.Files.MaxSize})

	files, err := l.FilesWith([]string{dir}, "nolint", "revive:")
	if err != nil {
		return nil, err
	}

	issues, err := issuesOf(l, files)
	if err != nil {
		return nil, err
	}

	var (
		sources       = make([]*source, len(files))
		errs          = make([]error, len(files))
		longest, wide = lineLimit(&cfg.Linter)
		n             = namesOf(&cfg.Linter, matches, linterName)
	)

	parallel.For(runtime.GOMAXPROCS(0), len(files), func(i int) {
		s := newSource(files[i], issues[files[i].Path], longest, wide)
		s.find(n)
		s.replace()

		if sources[i] = s; write && s.changed > 0 {
			errs[i] = s.write(l, files[i].Path)
		}
	})

	for i, s := range sources {
		out.Total += s.changed
		out.Files += min(s.changed, 1)

		for _, c := range s.comments {
			if found, is := c.left(n); is {
				line, text := c.line, c.text
				if write {
					line, text = s.lineAfter(c), c.rest()
				}

				out.Left = append(out.Left, left{rules.RelPath(dir, files[i].Path), line, text, found})
			}
		}
	}

	return out, errors.Join(errs...)
}

// issuesOf returns the issues in some files, by their paths.
func issuesOf(l *linter.Linter, files linter.Sources) (map[string][]issue, error) {
	var (
		mu    sync.Mutex
		paths = make([]string, len(files))
		found = map[string][]issue{}
	)

	for i, file := range files {
		paths[i] = file.Path
	}

	err := l.Run(paths, func() linter.Renderer {
		return func(issues []rules.Issue, _ linter.Sources) func() error {
			mu.Lock()
			defer mu.Unlock()

			for i := range issues {
				it := &issues[i]
				found[it.Path] = append(found[it.Path], issue{
					rule: rules.GetRuleName(it.ID), line: it.LineNumber(), limit: int(it.ArgInt1),
				})
			}

			return func() error { return nil }
		}
	})

	return found, err
}

// ruleSets returns the rules for all files, and those for some.
func ruleSets(cfg *rules.LinterConfig) []rules.RuleSet {
	sets := []rules.RuleSet{cfg.Rules}

	for _, over := range cfg.Overrides {
		if !over.Off {
			sets = append(sets, over.Rules)
		}
	}

	return sets
}

// lineLimit returns how long a line can be in any file, or 0 when no rule says so, and how many characters a
// tab counts as.
func lineLimit(cfg *rules.LinterConfig) (longest, tabWidth int) {
	tabWidth = 1

	for _, set := range ruleSets(cfg) {
		if !set.On(maxLineLength) {
			continue
		}

		if limit := set[maxLineLength].Max; limit != nil && (longest == 0 || int(*limit) < longest) {
			longest = int(*limit)
		} else if longest == 0 {
			longest = int(*rules.RuleNamed(maxLineLength).Defaults.Max)
		}

		if width := set[maxLineLength].TabWidth; width != nil {
			tabWidth = max(tabWidth, int(*width))
		}
	}

	return longest, tabWidth
}
