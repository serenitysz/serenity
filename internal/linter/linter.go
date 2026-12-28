package linter

import (
	"go/parser"
	"runtime"
	"sync/atomic"

	"github.com/serenitysz/serenity/internal/changes"
	"github.com/serenitysz/serenity/internal/rules"
)

type Linter struct {
	Write       bool
	Unsafe      bool
	MaxIssues   int // 0 means unlimited
	MaxFileSize int64
	Config      *rules.Config
	Workers     int
	ParseMode   parser.Mode
	ActiveRules *ActiveRules
	Cache       *cacheStore

	// exclude holds the globs of files.exclude.
	exclude   []rules.Glob
	overrides []override
	// anyConst is whether use-const checks some file: the others of its package need the facts too.
	anyConst bool
	// suppressed counts the issues that comments suppress in the packages linted.
	suppressed atomic.Int64
	// passes is the most times that the last Run fixed a package.
	passes atomic.Int64
	// mutating: fixes may rewrite files.
	mutating bool
	// lintGenerated lints generated files instead of skipping them.
	lintGenerated bool
	goVersions    goVersions
	// changes are those that the run is about, nil when it is about all the code.
	changes *changes.Set
	// changed counts the files with changes that the last Run linted.
	changed atomic.Int64
}

// Suppressed is how many issues comments suppressed in the last Run. A run that reaches its limit
// checks more or fewer packages each time, so the count means nothing then.
func (l *Linter) Suppressed() int { return int(l.suppressed.Load()) }

// FixPasses is how many times the last Run fixed the package that took the most, 0 when it fixed
// none.
func (l *Linter) FixPasses() int { return int(l.passes.Load()) }

// ChangedFiles is how many files with changes the last Run linted, when it was about changes. A run
// that reaches its limit does not get to all of them.
func (l *Linter) ChangedFiles() int { return int(l.changed.Load()) }

// constRule is the rule that looks at the whole package.
var constRule = rules.GetRuleName(rules.UseConstID)

// Options are a run's settings that do not come from the config file.
type Options struct {
	// Write applies safe fixes; with Unsafe, unsafe fixes too.
	Write  bool
	Unsafe bool
	// MaxIssues keeps only the first issues in output order, by path and then by position,
	// whatever the number of workers; 0 means no limit.
	MaxIssues int
	// MaxFileSize skips larger files; 0 means no limit.
	MaxFileSize int64
	// Changes leaves out the issues that the code had before them, unless it is nil.
	Changes *changes.Set
}

func New(config *rules.Config, opts Options) *Linter {
	l := &Linter{
		Write:       opts.Write,
		Unsafe:      opts.Unsafe,
		Config:      config,
		MaxIssues:   opts.MaxIssues,
		MaxFileSize: opts.MaxFileSize,
		Workers:     runtime.GOMAXPROCS(0),
		// No rule needs the parser's object resolution: use-const resolves the few
		// names it cares about itself.
		ParseMode: parser.ParseComments | parser.SkipObjectResolution,
		Cache:     newCacheStore(config),

		exclude:       rules.CompileGlobs(config.Files.Exclude),
		lintGenerated: config.Files.Generated == rules.GeneratedLint,
		changes:       opts.Changes,
	}

	l.Cache.goVersion = l.goVersions.of

	// The defaults fill in what a config that was not read from a file leaves out.
	set := rules.RuleSet{}.With(config.Linter.Rules)
	l.ActiveRules = newActiveRules(set, len(config.Linter.Overrides))
	l.anyConst = set.On(constRule)
	fixes := set.Fixes()

	for _, over := range config.Linter.Overrides {
		if over.Off {
			over = rules.Override{} // it covers no file, and the others keep their places
		}

		l.overrides = append(l.overrides, override{files: rules.CompileGlobs(over.Files), rules: over.Rules})
		l.anyConst = l.anyConst || over.Rules.On(constRule)
		fixes |= over.Rules.Fixes()
	}

	if l.mutating = l.Write && (fixes&rules.IssueFixableFlag != 0 || l.Unsafe && fixes != 0); l.mutating {
		l.MaxIssues = 0
	}

	return l
}
