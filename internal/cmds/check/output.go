package check

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
)

// writeFooter writes what ends the pretty format: the summary, and the commands that do more than this run.
func (r *report) writeFooter(s render.Screen) {
	text := render.Wrap(r.summary(), "      ")

	switch {
	case r.failed():
		s.Fail("%s", text)
	case r.fixed == r.total:
		s.Done("%s", text)
	default:
		s.Warn("%s", text)
	}

	if r.fixables+r.unsafeFixables > 0 || r.limitReached {
		fmt.Fprintln(s)
	}

	next := func(label, command, note string) { s.Detail(label, s.Paint(command, render.Bold), "", " • "+note) }

	fix := strings.Replace(r.again, "--staged", "--since HEAD", 1) // --write does not go with --staged
	if !r.writeMode {
		fix = withFlag(fix, " --write")
	}

	if r.fixables > 0 {
		next("fix", fix, pluralize(r.fixables, "issue"))
	}

	switch {
	case r.unsafeFixables > 0 && r.fixables > 0:
		next("unsafe", withFlag(fix, " --unsafe"), fmt.Sprintf("%d more", r.unsafeFixables))
	case r.unsafeFixables > 0:
		next("unsafe", withFlag(fix, " --unsafe"), pluralize(r.unsafeFixables, "issue"))
	}

	if r.limitReached {
		all := strings.Replace(r.again, fmt.Sprintf(" --max-issues %d", r.total), "", 1)
		next("all", withFlag(all, " --max-issues 0"), fmt.Sprintf("stopped at %d", r.total))
	}
}

// withFlag adds a flag to a command, at its start when there is a --, as what follows one is a path.
func withFlag(command, flag string) string {
	if strings.Contains(command, " -- ") {
		return strings.Replace(command, " check", " check"+flag, 1)
	}

	return command + flag
}

// summary counts the issues in a line. It is also the error of a run that fails.
func (r *report) summary() string {
	details := r.describe()
	if n, ok := r.suppressedTotal(); ok && n > 0 {
		details += fmt.Sprintf("; %d suppressed", n)
	}

	noun, where := r.about()
	text := fmt.Sprintf("%s found%s (%s)", pluralize(r.total, noun), where, details)

	if r.fixed > 0 {
		text += fmt.Sprintf(", %d fixed", r.fixed)
	}

	return text
}

// about returns what the issues of the run are called, and where they are from: "new issue", and
// " since origin/main" or " in staged files", in a run about changes.
func (r *report) about() (noun, where string) {
	switch {
	case r.changes == nil:
		return "issue", ""
	case r.changes.Staged:
		return "new issue", " in staged files"
	}

	since := r.changes.Since
	if len(since) == len(r.changes.Commit) && strings.Trim(since, "0123456789abcdef") == "" {
		since = version.ShortCommit(since)
	}

	return "new issue", " since " + since
}

// limit says that the run stopped at its limit, or nothing. Only a run without a limit can tell how
// many issues are left.
func (r *report) limit() string {
	if !r.limitReached {
		return ""
	}

	return fmt.Sprintf("Stopped at the limit of %d. Use --max-issues 0 to see all.", r.total)
}

// fixes says what the automatic fixes did and what they can do, or nothing.
func (r *report) fixes() string {
	parts := make([]string, 0, summaryParts)
	write := "--write"

	if r.changes != nil && r.changes.Staged {
		write += " --since HEAD" // it does not go with --staged
	}

	if r.fixed > 0 {
		parts = append(parts, fmt.Sprintf("%s automatically fixed", pluralize(r.fixed, "issue")))
	}

	if r.fixables > 0 {
		if !r.writeMode && r.unsafeFixables == 0 && r.fixed == 0 {
			return fixableText(r.fixables) + ". Use " + write + " to apply automatic fixes."
		}

		parts = append(parts, fixableText(r.fixables)+" with "+write)
	}

	if r.unsafeFixables > 0 {
		parts = append(parts, unsafeFixableText(r.unsafeFixables, write))
	}

	return joinSummaryParts(parts)
}

func (r *report) describe() string {
	parts := make([]string, 0, summaryParts)

	if r.errors > 0 {
		parts = append(parts, pluralize(r.errors, "error"))
	}

	if r.warnings > 0 {
		parts = append(parts, pluralize(r.warnings, "warning"))
	}

	if r.infos > 0 {
		parts = append(parts, pluralize(r.infos, "info diagnostic"))
	}

	return joinSummaryParts(parts)
}

// finish writes what comes after the issues on stderr, and returns the error that ends the run. The
// footer of a run that fails is in that error.
func (r *report) finish(outs []*output) error {
	onStderr := prettyOnStderr(outs)
	isConcise := func(o *output) bool { return o.spec.format == formatConcise }
	s := render.ScreenOn(os.Stderr, os.Stderr)

	switch {
	case onStderr && r.total > 0 && (!r.failed() || r.unchecked != nil):
		r.writeFooter(s)
	case onStderr && r.changes != nil && r.total == 0:
		// Without a word, a run that compared with the wrong branch would look the same.
		_, since := r.about()
		kind := "changed"

		if r.changes.Staged {
			kind, since = "staged", ""
		}

		if r.changedFiles > 0 {
			s.Done("no new issues in %s%s", pluralize(r.changedFiles, kind+" file"), since)
		} else {
			s.Info("no %s Go files to check%s", kind, since)
		}
	case !onStderr && r.limitReached && slices.ContainsFunc(outs, isConcise):
		// concise has only issues, so nothing else tells that there can be more.
		s.Warn("stopped at the limit of %d, see all with --max-issues 0", r.total)
	}

	if r.unchecked != nil {
		return r.unchecked
	}

	return r.result(!onStderr)
}

// result returns the error that ends the run: a summaryError when the issues reach the
// fail-on threshold, nil otherwise. quiet hides the footer when no pretty output runs.
func (r *report) result(quiet bool) error {
	if !r.failed() {
		return nil
	}

	return summaryError{r, quiet}
}

func fixableText(count int) string {
	if count == 1 {
		return "1 issue is fixable"
	}

	return fmt.Sprintf("%d issues are fixable", count)
}

func unsafeFixableText(count int, write string) string {
	if count == 1 {
		return "1 issue requires " + write + " --unsafe to apply automatic fixes"
	}

	return fmt.Sprintf("%d issues require %s --unsafe to apply automatic fixes", count, write)
}

// summaryParts is the most a summary line lists: three severities, or three fix states.
const summaryParts = 3

// joinSummaryParts joins parts as an English list: "a", "a and b", "a, b, and c".
func joinSummaryParts(parts []string) string {
	last := len(parts) - 1

	var b strings.Builder

	for i, part := range parts {
		switch {
		case i == 0:
		case i < last:
			b.WriteString(", ")
		case i == 1:
			b.WriteString(" and ") // exactly two parts
		default:
			b.WriteString(", and ")
		}

		b.WriteString(part)
	}

	return b.String()
}

// summaryError ends a run whose issues reach the fail-on threshold (exit code 1).
type summaryError struct {
	report *report
	quiet  bool
}

func (e summaryError) Error() string {
	return e.report.summary()
}

func (e summaryError) Unwrap() error {
	return exception.ErrIssues
}

func (e summaryError) WriteCLI(w io.Writer, _ bool) {
	if !e.quiet {
		e.report.writeFooter(render.ScreenOn(w, w))
	}
}

func pluralize(count int, singular string) string {
	if count == 1 {
		return "1 " + singular
	}

	return fmt.Sprintf("%d %ss", count, singular)
}
