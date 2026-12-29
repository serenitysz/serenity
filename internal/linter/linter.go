package linter

import (
	"go/parser"
	"os"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/serenitysz/serenity/internal/changes"
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/rules"
)

type Linter struct {
	Write     bool
	Unsafe    bool
	MaxIssues int // 0 means unlimited
	Workers   int
	ParseMode parser.Mode

	// main is the project of the config that New got. projects has it, and those of the configs that the walk found
	// in other folders. Only the walk adds to them.
	main     *project
	projects []*project
	configs  *config.Reader // nil when there is only that one config
	folder   string         // the current one
	places   map[string]located
	// maxFileSize is for all the projects, unless it is nil.
	maxFileSize *int64
	// origin is what the caches of the projects share.
	origin func() cacheOrigin

	// suppressed counts the issues that comments suppress in the packages linted.
	suppressed atomic.Int64
	// passes is the most times that the last Run fixed a package.
	passes atomic.Int64
	// off and linted are whether the last Run left out code because a config turns the linter off, and whether it
	// had a file to lint.
	off        bool
	linted     atomic.Bool
	goVersions goVersions
	// today tells which suppressions are over.
	today rules.Day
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

// Linted reports whether the last Run had a file to lint.
func (l *Linter) Linted() bool { return l.linted.Load() }

// Off reports whether the last Run left out code because a config turns the linter off.
func (l *Linter) Off() bool { return l.off || bool(l.main.config.Linter.Off) }

// constRule is the rule that looks at the whole package.
var constRule = rules.GetRuleName(rules.UseConstID)

// Options are a run's settings that do not come from the config file.
type Options struct {
	// Write applies safe fixes; with Unsafe, unsafe fixes too. All of them, so there is no limit of issues then.
	Write  bool
	Unsafe bool
	// MaxIssues keeps only the first issues in output order, by path and then by position,
	// whatever the number of workers; 0 means no limit.
	MaxIssues int
	// MaxFileSize skips larger files, whatever the configs say, unless it is nil; 0 means no limit.
	MaxFileSize *int64
	// Changes leaves out the issues that the code had before them, unless it is nil.
	Changes *changes.Set
	// Configs reads the configs of other folders than the current one. The closest one to a file applies to it.
	// Without a reader, the config of New does to all of them.
	Configs *config.Reader
}

// New returns a linter for the code in the current folder, whose config cfg is.
func New(cfg *rules.Config, opts Options) *Linter {
	l := &Linter{
		Write:     opts.Write,
		Unsafe:    opts.Unsafe,
		MaxIssues: opts.MaxIssues,
		Workers:   runtime.GOMAXPROCS(0),
		// No rule needs the parser's object resolution: use-const resolves the few
		// names it cares about itself.
		ParseMode: parser.ParseComments | parser.SkipObjectResolution,

		configs:     opts.Configs,
		maxFileSize: opts.MaxFileSize,
		changes:     opts.Changes,
		today:       rules.Today(),
	}

	if l.Write {
		l.MaxIssues = 0
	}

	if l.configs != nil {
		l.folder, _ = os.Getwd()
	}

	l.origin = sync.OnceValue(func() cacheOrigin { return newCacheOrigin(l.today, l.goVersions.of) })
	l.main = l.projectOf(cfg)

	return l
}
