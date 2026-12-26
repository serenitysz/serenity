// @serenity-ignore-all error-not-wrapped: its errors come from the exception constructors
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

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/rules"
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
	if err := validateOptions(opts); err != nil {
		return err
	}

	targets, err := normalizeTargets(args)
	if err != nil {
		return err
	}

	cfg, err := loadConfig(opts.ConfigPath)
	if err != nil {
		return err
	}

	failOn, err := resolveFailOn(opts.FailOn, cfg)
	if err != nil {
		return err
	}

	maxIssues, err := resolveMaxIssues(cmd, cfg)
	if err != nil {
		return err
	}

	l := linter.New(cfg, linter.Options{
		Write:       opts.Write,
		Unsafe:      opts.Unsafe,
		MaxIssues:   maxIssues,
		MaxFileSize: opts.MaxFileSize,
	})

	// The linter lifts the limit when fixes can rewrite files; report against the limit it uses.
	effectiveMax := l.MaxIssues

	issues, err := lintTargets(l, targets)
	if err != nil {
		return err
	}

	rep := newReport(issues, failOn, effectiveMax, l.Workers)
	rep.writeMode = opts.Write

	prettyOnStderr, err := emit(rep, outs)
	if err != nil {
		return err
	}

	if prettyOnStderr && !rep.failed() && rep.total() > 0 {
		writeFooter(os.Stderr, rep.footer(), false)
	}

	return rep.result(!prettyOnStderr)
}

func validateOptions(opts *CheckOptions) error {
	if opts != nil && opts.Unsafe && !opts.Write {
		return exception.WithHint(
			exception.CommandError("--unsafe requires --write"),
			"run serenity check --write --unsafe",
		)
	}

	return nil
}

func resolveFailOn(flag string, cfg *rules.LinterOptions) (rules.FailOn, error) {
	if flag != "" {
		failOn, ok := rules.ParseFailOn(strings.ToLower(strings.TrimSpace(flag)))
		if !ok {
			return failOn, exception.WithHint(
				exception.CommandError("unknown --fail-on value %q", flag),
				"use error, warn, info or never",
			)
		}

		return failOn, nil
	}

	if cfg != nil && cfg.Linter.FailOn != "" {
		failOn, ok := rules.ParseFailOn(strings.ToLower(strings.TrimSpace(cfg.Linter.FailOn)))
		if !ok {
			return failOn, exception.WithHint(
				exception.ConfigError("unknown linter.failOn value %q", cfg.Linter.FailOn),
				"use error, warn, info or never",
			)
		}

		return failOn, nil
	}

	return rules.DefaultFailOn, nil
}

func resolveMaxIssues(cmd *cobra.Command, cfg *rules.LinterOptions) (int, error) {
	maxIssues, err := cmd.Flags().GetInt("max-issues")

	if err != nil {
		return 0, exception.InternalError("could not read --max-issues: %w", err)
	}

	if !cmd.Flags().Changed("max-issues") {
		maxIssues = int(cfg.GetMaxIssues())
	}

	return maxIssues, nil
}

// normalizeTargets turns the command's arguments into absolute paths to lint: it accepts Go
// package patterns (./..., dir/...), rejects missing paths and non-Go files, and drops targets
// already covered by another one so no file is linted or reported twice.
func normalizeTargets(args []string) ([]string, error) {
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

func lintTargets(l *linter.Linter, targets []string) ([]rules.Issue, error) {
	var all []rules.Issue
	limit := l.MaxIssues
	remaining := limit

	for _, p := range targets {
		if limit > 0 && remaining == 0 {
			break
		}

		if limit > 0 {
			l.MaxIssues = remaining
		}

		issues, err := l.ProcessPath(p)
		if err != nil {
			return nil, exception.InternalError("could not lint %q: %w", p, err)
		}

		if all == nil {
			all = issues
		} else {
			all = append(all, issues...)
		}

		if limit > 0 {
			remaining = max(0, remaining-len(issues))
		}
	}

	l.MaxIssues = limit

	return all, nil
}

// output is one opened destination of a --format value. Writers buffer their own bytes and
// write them in large blocks, so w is the file itself: once a writer returns, everything it
// wrote is out, and the footer that follows on stderr cannot overtake it.
type output struct {
	w       io.Writer
	file    *os.File
	spec    outputSpec
	written bool
}

func (o *output) name() string {
	switch {
	case o.spec.path != "":
		return o.spec.path
	case o.spec.format.isMachine():
		return "stdout"
	default:
		return "stderr"
	}
}

// guardOutputs refuses an output file that is the config in use or a Go source file.
// Outputs are created, and so truncated, before the config is read and the code linted,
// so `-f json=serenity.json` would otherwise erase the config it was about to load.
func guardOutputs(specs []outputSpec, configPath string) error {
	if configPath == "" {
		// A failing search is reported by loadConfig, with its own hint.
		configPath, _ = config.SearchConfigPath()
	}

	configInfo, _ := os.Stat(configPath)

	for _, spec := range specs {
		switch {
		case spec.path == "":
		case strings.EqualFold(filepath.Ext(spec.path), ".go"):
			return exception.WithHint(
				exception.CommandError("output file %q is a Go source file", spec.path),
				"write the report to a file such as serenity.json or serenity.sarif",
			)
		case configInfo != nil && sameFile(spec.path, configInfo):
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
			f, err := os.Create(spec.path)
			if err != nil {
				return outs, exception.WithHint(
					exception.CommandError("could not create output file %q: %v", spec.path, err),
					"check that the directory exists and is writable",
				)
			}

			o.file = f
			o.w = f
		case spec.format.isMachine():
			o.w = os.Stdout
		default:
			o.w = os.Stderr
		}

		outs = append(outs, o)
	}

	return outs, nil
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

// emit writes the report in every requested format. It reports whether pretty output went
// to stderr, which is when the human footer belongs there too.
func emit(rep *report, outs []*output) (bool, error) {
	prettyOnStderr := false

	for _, o := range outs {
		if o.spec.format == formatPretty && o.spec.path == "" {
			prettyOnStderr = true
		}

		if err := writeFormat(rep, o); err != nil {
			return prettyOnStderr, err
		}
	}

	return prettyOnStderr, nil
}

func writeFormat(rep *report, o *output) error {
	var err error

	switch o.spec.format {
	case formatPretty:
		r := newIssueRenderer(o.w, rep.cwd, nil, o.spec.path != "")
		err = r.writeAll(rep)
	case formatConcise:
		err = writeConcise(o.w, rep)
	case formatJSON:
		err = writeJSON(o.w, rep)
	case formatSARIF:
		err = writeSARIF(o.w, rep)
	case formatGitHub:
		err = writeGitHub(o.w, rep)
	}

	o.written = true

	if err != nil {
		return exception.InternalError("could not write %s output to %s: %w", o.spec.format, o.name(), err)
	}

	return nil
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
			_ = writeJSONError(o.w, runErr)
		} else {
			_ = writeSARIFError(o.w, runErr, ciBase(cwd))
		}

		o.written = true
	}
}

// withTrailingSeparator returns dir ending in one path separator, so a prefix test against it
// matches only paths inside dir, never a sibling such as dir2.
func withTrailingSeparator(dir string) string {
	return strings.TrimSuffix(dir, string(os.PathSeparator)) + string(os.PathSeparator)
}
