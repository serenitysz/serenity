package linter

import (
	"go/parser"
	"runtime"
	"sync/atomic"

	"github.com/serenitysz/serenity/internal/rules"
)

type Linter struct {
	Write       bool
	Unsafe      bool
	MaxIssues   int // 0 means unlimited
	MaxFileSize int64
	Config      *rules.LinterOptions
	Workers     int
	ParseMode   parser.Mode
	ActiveRules *ActiveRules
	Cache       *cacheStore

	// exclude holds the patterns of go.exclude.
	exclude []rules.ExcludePattern
	// suppressed counts the issues that comments suppress in the packages linted.
	suppressed atomic.Int64
	// passes is the most times that the last Run fixed a package.
	passes atomic.Int64
	// mutating: fixes may rewrite files.
	mutating bool
	// lintGenerated lints generated files instead of skipping them.
	lintGenerated bool
}

// Suppressed is how many issues comments suppressed in the last Run. A run that reaches its limit
// checks more or fewer packages each time, so the count means nothing then.
func (l *Linter) Suppressed() int { return int(l.suppressed.Load()) }

// FixPasses is how many times the last Run fixed the package that took the most, 0 when it fixed
// none.
func (l *Linter) FixPasses() int { return int(l.passes.Load()) }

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
}

func New(config *rules.LinterOptions, opts Options) *Linter {
	write, unsafe, maxIssues, maxFileSize := opts.Write, opts.Unsafe, opts.MaxIssues, opts.MaxFileSize
	workers := runtime.GOMAXPROCS(0)
	activeRules := BuildActiveRules(config)
	autofix := write || config.ShouldAutofix()
	mutating := (activeRules.HasAutofixRules && autofix) || (activeRules.HasUnsafeAutofixRules && write && unsafe)
	effectiveMaxIssues := maxIssues
	// No rule needs the parser's object resolution: always-prefer-const resolves the few
	// names it cares about itself.
	parseMode := parser.ParseComments | parser.SkipObjectResolution

	if mutating {
		effectiveMaxIssues = 0
	}

	if perf := config.Performance; perf != nil && perf.Use && perf.Threads != nil && *perf.Threads > 0 {
		workers = *perf.Threads
	}

	var exclude []rules.ExcludePattern
	if config.File != nil && config.File.Exclude != nil {
		exclude = rules.CompileExcludes(*config.File.Exclude)
	}

	return &Linter{
		Write:       write,
		Unsafe:      unsafe,
		Config:      config,
		MaxIssues:   effectiveMaxIssues,
		MaxFileSize: maxFileSize,
		Workers:     workers,
		ParseMode:   parseMode,
		ActiveRules: activeRules,
		Cache:       newCacheStore(config, mutating),

		exclude:       exclude,
		mutating:      mutating,
		lintGenerated: config.LintsGenerated(),
	}
}
