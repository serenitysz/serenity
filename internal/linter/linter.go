package linter

import (
	"go/parser"
	"runtime"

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

	// commentsOnDemand parses comments only in files that have a suppression marker. Off
	// when fixes may rewrite files: they must keep their comments.
	commentsOnDemand bool
	// lintGenerated lints generated files instead of skipping them.
	lintGenerated bool
}

// Options are a run's settings that do not come from the config file.
type Options struct {
	// Write applies safe fixes; with Unsafe, unsafe fixes too.
	Write  bool
	Unsafe bool
	// MaxIssues stops the run after that many issues; 0 means no limit.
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

	// Limited runs should be deterministic: stop after the first issues in
	// traversal order instead of whichever packages finish first.
	if effectiveMaxIssues > 0 {
		workers = 1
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
		Cache:       newCacheStore(config, mutating, unsafe),

		commentsOnDemand: !mutating,
		lintGenerated:    config.LintsGenerated(),
	}
}
