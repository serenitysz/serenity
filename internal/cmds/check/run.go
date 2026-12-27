// @serenity-ignore-file no-unwrapped-errors: its errors come from the exception constructors
//
// This file wires the command together. Every error it passes on was built by the exception
// constructors, with its kind, context and hint, so wrapping it again would only repeat them.
package check

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/changes"
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/suggest"
	"github.com/spf13/cobra"
)

func Run(cmd *cobra.Command, args []string, opts *CheckOptions) error {
	if opts == nil {
		opts = &CheckOptions{}
	}

	specs, err := resolveOutputs(opts.Formats)
	if err == nil {
		err = guardOutputs(specs, opts.ConfigPath)
	}

	if err != nil {
		return err
	}

	// Open every destination before linting: a bad output path fails in milliseconds, and a
	// failed run never leaves half-written documents behind.
	outs, err := openOutputs(specs)
	opts.ForPeople = len(outs) == 1 && prettyOnStderr(outs)

	if err == nil {
		err = run(cmd, args, opts, outs)
	}

	if err != nil && !errors.Is(err, exception.ErrIssues) {
		writeErrorDocuments(outs, err)
	}

	if cerr := closeOutputs(outs); err == nil {
		err = cerr
	}

	return err
}

func run(cmd *cobra.Command, args []string, opts *CheckOptions, outs []*output) error {
	if err := validateOptions(cmd, opts); err != nil {
		return err
	}

	if err := resolveLinks(outs); err != nil {
		return err
	}

	targets, err := ResolveTargets(args)
	if err != nil {
		return err
	}

	cfg, err := LoadConfig(opts.ConfigPath)
	if err != nil {
		return err
	}

	failOn, err := resolveFailOn(opts.FailOn, cfg)
	if err != nil {
		return err
	}

	if cfg.Linter.Off {
		render.Warnf("nothing was checked: the config sets linter.use to false")

		targets = nil
	}

	options, err := resolveOptions(cmd, opts, cfg, targets)
	if err != nil {
		return err
	}

	defer options.Changes.Close()

	l := linter.New(cfg, options)

	rep := newReport(failOn)
	rep.writeMode, rep.changes = opts.Write, options.Changes
	docs := newDocuments(rep, outs)

	if err := l.Run(targets, docs.newRenderer); err != nil {
		return err
	}

	// The linter lifts the limit when fixes can rewrite files; report against the one it used.
	rep.suppressed, rep.fixPasses, rep.changedFiles = l.Suppressed(), l.FixPasses(), l.ChangedFiles()
	rep.limitReached = l.MaxIssues > 0 && rep.total >= l.MaxIssues

	if err := docs.close(); err != nil {
		return err
	}

	return rep.finish(outs)
}

func validateOptions(cmd *cobra.Command, opts *CheckOptions) error {
	since := cmd.Flags().Changed("since")

	switch {
	case opts.Unsafe && !opts.Write:
		return exception.WithHint(
			exception.CommandError("--unsafe requires --write"),
			"run serenity check --write --unsafe",
		)
	case opts.Staged && opts.Write:
		return exception.WithHint(
			exception.CommandError("--staged cannot be used with --write, which fixes the files and not what git has staged"),
			"run serenity check --write --since HEAD, and then git add the files",
		)
	case opts.Staged && (opts.Changed || since):
		return exception.WithHint(
			exception.CommandError("--staged cannot be used with --changed or --since"),
			"it compares what git has staged with HEAD, and they compare the files with another commit",
		)
	case since && opts.Since == "":
		return exception.WithHint(
			exception.CommandError("--since is empty"),
			"name a branch or a commit, such as --since origin/main; a variable that is not set gives an empty one",
		)
	}

	return nil
}

func resolveFailOn(flag string, cfg *rules.Config) (rules.FailOn, error) {
	if flag == "" {
		failOn, _ := rules.ParseFailOn(cfg.Issues.FailOn) // checked when the config was read
		return failOn, nil
	}

	failOn, ok := rules.ParseFailOn(strings.ToLower(strings.TrimSpace(flag)))
	if !ok {
		return failOn, exception.WithHint(
			exception.CommandError("unknown --fail-on value %q", flag),
			suggest.Hint(flag, "error", "warn", "info", "never"),
		)
	}

	return failOn, nil
}

// resolveOptions returns the options of a run over targets. The limits of the flags come before those
// of the config.
func resolveOptions(
	cmd *cobra.Command, opts *CheckOptions, cfg *rules.Config, targets []string,
) (linter.Options, error) {
	maxIssues, err := cmd.Flags().GetInt("max-issues")
	if err != nil {
		return linter.Options{}, exception.InternalError("could not read --max-issues: %w", err)
	}

	if !cmd.Flags().Changed("max-issues") {
		maxIssues = int(cfg.Issues.Max)
	}

	maxFileSize := opts.MaxFileSize
	if !cmd.Flags().Changed("max-file-size") {
		maxFileSize = cfg.Files.MaxSize
	}

	set, err := findChanges(opts, cfg, targets)

	return linter.Options{
		Write: opts.Write, Unsafe: opts.Unsafe, MaxIssues: maxIssues, MaxFileSize: maxFileSize, Changes: set,
	}, err
}

// findChanges returns the changes that the run is about, nil when it is about all the code.
func findChanges(opts *CheckOptions, cfg *rules.Config, targets []string) (*changes.Set, error) {
	switch {
	case len(targets) == 0:
		return nil, nil
	case opts.Staged:
		return changes.FindStaged(targets)
	case opts.Since != "":
		return changes.Find(targets, opts.Since)
	case opts.Changed:
		return changes.Find(targets, cfg.Git.Base)
	default:
		return nil, nil
	}
}

// ResolveTargets turns the command's arguments into absolute paths to lint: it accepts Go
// package patterns (./..., dir/...), rejects missing paths and non-Go files, and drops targets
// already covered by another one so no file is linted or reported twice.
func ResolveTargets(args []string) ([]string, error) {
	if len(args) == 0 {
		args = []string{"."}
	}

	targets := make([]lintTarget, 0, len(args))

	for _, arg := range args {
		p := arg

		if p == "..." || strings.HasSuffix(p, "/...") || strings.HasSuffix(p, string(os.PathSeparator)+"...") {
			p = strings.TrimSuffix(p, "...")
		}

		if p == "" {
			p = "."
		}

		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, exception.InternalError("could not resolve %q: %w", arg, err)
		}

		info, err := os.Stat(abs)
		if err != nil {
			if os.IsNotExist(err) {
				return nil, exception.WithHint(
					exception.CommandError("path %q does not exist", arg),
					"pass a Go file, a directory or a pattern such as ./...",
				)
			}

			return nil, exception.CommandError("could not access %q: %v", arg, err)
		}

		if !info.IsDir() && filepath.Ext(abs) != ".go" {
			return nil, exception.WithHint(
				exception.CommandError("%q is not a Go file", arg),
				"pass .go files, directories or a pattern such as ./...",
			)
		}

		targets = append(targets, lintTarget{path: abs, isDir: info.IsDir()})
	}

	return targetPaths(targets), nil
}

// targetPaths returns the paths of targets that no other target covers, in output order: an
// issue limit then keeps the first issues of the whole run whatever the order of the arguments.
func targetPaths(targets []lintTarget) []string {
	kept := make([]lintTarget, 0, len(targets))

	for i := range targets {
		if !targets[i].coveredBy(targets, i) {
			kept = append(kept, targets[i])
		}
	}

	slices.SortFunc(kept, func(a, b lintTarget) int {
		return strings.Compare(a.sortKey(), b.sortKey())
	})

	paths := make([]string, len(kept))
	for i := range kept {
		paths[i] = kept[i].path
	}

	return paths
}

type lintTarget struct {
	path  string
	isDir bool
}

// sortKey orders targets like the paths of the files in them: a directory sorts as the prefix
// its files share, so a-b comes before a.
func (t lintTarget) sortKey() string {
	if t.isDir {
		return withTrailingSeparator(t.path)
	}

	return t.path
}

// coveredBy reports whether t repeats an earlier target or lies inside another directory
// target, so overlapping arguments keep only the widest one.
func (t lintTarget) coveredBy(all []lintTarget, self int) bool {
	for j, other := range all {
		switch {
		case j == self:
			continue
		case other.path == t.path:
			if j < self {
				return true
			}
		case other.isDir && strings.HasPrefix(t.path, withTrailingSeparator(other.path)):
			return true
		}
	}

	return false
}

// output is one opened destination of a --format value. Output comes
// in large chunks, so w is the file itself: whatever was written is out, and the footer that
// follows on stderr cannot overtake it.
type output struct {
	w       io.Writer
	file    *os.File
	links   *linkStyle // nil: no links
	spec    outputSpec
	written bool
}

func (o *output) name() string {
	switch {
	case o.spec.path != "":
		return o.spec.path
	case o.spec.onStderr():
		return "stderr"
	default:
		return "stdout"
	}
}

// guardOutputs refuses an output file that is the config in use or a Go source file.
// Outputs are created, and so truncated, before the config is read and the code linted,
// so `-f json=serenity.json` would otherwise erase the config it was about to load.
func guardOutputs(specs []outputSpec, configPath string) error {
	if configPath == "" {
		// A failing search is reported by LoadConfig, with its own hint. It can fail because the
		// folder has two configs, which IsConfigFile protects.
		configPath, _ = config.SearchConfigPath()
	}

	configInfo, _ := os.Stat(configPath)

	for _, spec := range specs {
		switch {
		case spec.path == "":
		case strings.EqualFold(filepath.Ext(spec.path), ".go"):
			return exception.WithHint(
				exception.CommandError("output file %q is a Go source file", spec.path),
				"write the report to a file such as serenity-report.json or serenity.sarif",
			)
		case configInfo != nil && sameFile(spec.path, configInfo), config.IsConfigFile(spec.path):
			return exception.WithHint(
				exception.CommandError("output file %q is the configuration file", spec.path),
				"write the report to another file, such as serenity-report.json",
			)
		}
	}

	return nil
}

func sameFile(path string, info os.FileInfo) bool {
	other, err := os.Stat(path)
	return err == nil && os.SameFile(other, info)
}

// openOutputs opens every destination. On error it returns the ones it opened, so the
// caller can still put an error document in them.
func openOutputs(specs []outputSpec) ([]*output, error) {
	outs := make([]*output, 0, len(specs))

	for _, spec := range specs {
		o := &output{spec: spec}

		switch {
		case spec.path != "":
			f, err := createOutput(spec.path)
			if err != nil && spec.auto {
				continue // such as in a container that does not have the file
			}

			if err != nil {
				return outs, exception.WithHint(
					exception.CommandError("could not create output file %q: %v", spec.path, err),
					"check that the directory exists and is writable",
				)
			}

			o.file = f
			o.w = f
		case spec.onStderr():
			o.w = os.Stderr
		default:
			o.w = os.Stdout
		}

		outs = append(outs, o)
	}

	return outs, nil
}

// createOutput opens an output file, empty unless it is the summary of a step.
func createOutput(path string) (*os.File, error) {
	if path == os.Getenv(summaryEnv) {
		return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	}

	return os.Create(path)
}

func closeOutputs(outs []*output) error {
	var first error

	for _, o := range outs {
		if o.file != nil {
			if err := o.file.Close(); err != nil && first == nil {
				first = exception.InternalError("could not close %s: %w", o.name(), err)
			}
		}
	}

	return first
}

// writeErrorDocuments gives json and sarif readers that have not received a report a
// document that describes the failure, so they never get empty or doubled output. The
// message also goes to stderr through the caller.
func writeErrorDocuments(outs []*output, runErr error) {
	cwd, _ := os.Getwd()

	for _, o := range outs {
		if o.written || !o.spec.format.carriesErrors() {
			continue
		}

		if o.spec.format == formatJSON {
			_ = WriteJSONError(o.w, runErr)
		} else {
			base, _ := ciBase(cwd)
			_ = writeSARIFError(o.w, runErr, base)
		}

		o.written = true
	}
}

// WriteUsageError writes the document of a command line with an error, for a reader that asked
// for one on stdout with these --format values. Other formats get nothing: the error is on stderr.
func WriteUsageError(w io.Writer, formats []string, err error) {
	if len(formats) == 0 {
		formats = []string{os.Getenv(formatEnv)}
	}

	for item := range strings.SplitSeq(strings.Join(formats, ","), ",") {
		format, ok := parseFormat(strings.ToLower(strings.TrimSpace(item)))
		if ok && format.carriesErrors() {
			writeErrorDocuments([]*output{{w: w, spec: outputSpec{format: format}}}, err)
			return
		}
	}
}

// withTrailingSeparator returns dir ending in one path separator, so a prefix test against it
// matches only paths inside dir, never a sibling such as dir2.
func withTrailingSeparator(dir string) string {
	return strings.TrimSuffix(dir, string(os.PathSeparator)) + string(os.PathSeparator)
}
