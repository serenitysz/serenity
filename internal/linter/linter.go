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
}

func New(write, unsafe bool, config *rules.LinterOptions, maxIssues int, maxFileSize int64) *Linter {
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
	}
}
