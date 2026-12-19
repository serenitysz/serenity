package check

import (
	"fmt"
	"io"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
)

// footer is the one-line summary the pretty format prints after the issues.
func (r *report) footer() string {
	base := fmt.Sprintf("%s found (%s)", pluralize(r.total(), "issue"), r.describe())

	if r.fixables == 0 {
		if r.fixed == 0 && r.unsafeFixables == 0 {
			return base
		}
	}

	parts := make([]string, 0, 3)

	if r.fixed > 0 {
		parts = append(parts, fmt.Sprintf("%s automatically fixed", pluralize(r.fixed, "issue")))
	}

	if r.fixables > 0 {
		if !r.writeMode && r.unsafeFixables == 0 && r.fixed == 0 {
			return fmt.Sprintf("%s, %s. Use --write to apply automatic fixes.", base, fixableText(r.fixables))
		}

		parts = append(parts, fixableWithWriteText(r.fixables))
	}

	if r.unsafeFixables > 0 {
		parts = append(parts, unsafeFixableText(r.unsafeFixables))
	}

	return fmt.Sprintf("%s, %s", base, joinSummaryParts(parts))
}

func (r *report) describe() string {
	parts := make([]string, 0, 3)

	if r.errors > 0 {
		parts = append(parts, pluralize(r.errors, "error"))
	}

	if r.warnings > 0 {
		parts = append(parts, pluralize(r.warnings, "warning"))
	}

	if r.infos > 0 {
		parts = append(parts, pluralize(r.infos, "info diagnostic"))
	}

	switch len(parts) {
	case 0:
		return "no issues"
	case 1:
		return parts[0]
	case 2:
		return parts[0] + " and " + parts[1]
	default:
		return parts[0] + ", " + parts[1] + ", and " + parts[2]
	}
}

// result returns the error that ends the run: a summaryError when the issues reach the
// fail-on threshold, nil otherwise. quiet hides the footer when no pretty output runs.
func (r *report) result(quiet bool) error {
	if !r.failed() {
		return nil
	}

	return summaryError{message: r.footer(), quiet: quiet}
}

func fixableText(count int) string {
	if count == 1 {
		return "1 issue is fixable"
	}

	return fmt.Sprintf("%d issues are fixable", count)
}

func fixableWithWriteText(count int) string {
	if count == 1 {
		return "1 issue is fixable with --write"
	}

	return fmt.Sprintf("%d issues are fixable with --write", count)
}

func unsafeFixableText(count int) string {
	if count == 1 {
		return "1 issue requires --write --unsafe to apply automatic fixes"
	}

	return fmt.Sprintf("%d issues require --write --unsafe to apply automatic fixes", count)
}

func joinSummaryParts(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	case 2:
		return parts[0] + " and " + parts[1]
	default:
		return parts[0] + ", " + parts[1] + ", and " + parts[2]
	}
}

// summaryError ends a run whose issues reach the fail-on threshold (exit code 1).
type summaryError struct {
	message string
	quiet   bool
}

func (e summaryError) Error() string {
	return e.message
}

func (e summaryError) Unwrap() error {
	return exception.ErrIssues
}

func (e summaryError) WriteCLI(w io.Writer, noColor bool) {
	if e.quiet {
		return
	}

	writeFooter(w, e.message, noColor)
}

func writeFooter(w io.Writer, message string, noColor bool) {
	_, _ = fmt.Fprintf(w, "%s\n", render.Paint(message, render.Yellow, noColor))
}

func pluralize(count int, singular string) string {
	if count == 1 {
		return "1 " + singular
	}

	return fmt.Sprintf("%d %ss", count, singular)
}
