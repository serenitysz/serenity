// Package exception builds the errors of the CLI. It hands some back unchanged on purpose, so they keep their identity.
//
//serenity:ignore-file no-unwrapped-errors: this package builds the CLI's errors
package exception

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/serenitysz/serenity/internal/render"
)

var (
	// ErrCommand marks a command that could not run: bad flags, arguments or paths, or something that the
	// system refuses, such as a file that cannot be written. Exit code 2.
	ErrCommand = errors.New("command failed")
	// ErrConfig marks a configuration file that cannot be found, read or parsed. Exit code 2.
	ErrConfig = errors.New("invalid configuration")
	// ErrInternal marks a bug of Serenity. Exit code 3.
	ErrInternal = errors.New("internal error")
	// ErrIssues marks a run that found issues at or above the fail-on threshold. Exit code 1.
	ErrIssues = errors.New("issues found")
)

const (
	ExitOK       = 0
	ExitIssues   = 1
	ExitUsage    = 2
	ExitInternal = 3
)

type CLIWritableError interface {
	WriteCLI(w io.Writer, noColor bool)
}

func ExitCode(err error) int {
	switch {
	case err == nil:
		return ExitOK
	case errors.Is(err, ErrIssues):
		return ExitIssues
	case errors.Is(err, ErrCommand), errors.Is(err, ErrConfig):
		return ExitUsage
	default:
		return ExitInternal
	}
}

// Kind names the error class for machine-readable output: issues, usage, config or internal.
func Kind(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrIssues):
		return "issues"
	case errors.Is(err, ErrCommand):
		return "usage"
	case errors.Is(err, ErrConfig):
		return "config"
	default:
		return "internal"
	}
}

func CommandError(format string, args ...any) error {
	return wrap(ErrCommand, format, args...)
}

func ConfigError(format string, args ...any) error {
	return wrap(ErrConfig, format, args...)
}

type hintedError struct {
	err  error
	hint string
}

func (e hintedError) Error() string { return e.err.Error() }
func (e hintedError) Unwrap() error { return e.err }

// WithHint attaches a short next step to err. Hint returns it.
func WithHint(err error, hint string) error {
	if err == nil || hint == "" {
		return err
	}

	return hintedError{err: err, hint: hint}
}

// Hint returns the next step attached with WithHint, if any.
func Hint(err error) string {
	var h hintedError
	if errors.As(err, &h) {
		return h.hint
	}

	return ""
}

func InternalError(format string, args ...any) error {
	return wrap(ErrInternal, format, args...)
}

func wrap(kind error, format string, args ...any) error {
	if existing := passthroughWrappedError(format, args...); existing != nil {
		return existing
	}

	allArgs := make([]any, 0, len(args)+1)
	allArgs = append(allArgs, kind)
	allArgs = append(allArgs, args...)

	return fmt.Errorf("%w: "+format, allArgs...)
}

// Message returns what an error says to people, without its kind.
func Message(err error) string {
	if err == nil {
		return ""
	}

	msg := err.Error()

	for {
		trimmed := strings.TrimPrefix(msg, ErrCommand.Error()+": ")
		if trimmed != msg {
			msg = trimmed
			continue
		}

		trimmed = strings.TrimPrefix(msg, ErrInternal.Error()+": ")
		if trimmed != msg {
			msg = trimmed
			continue
		}

		trimmed = strings.TrimPrefix(msg, ErrConfig.Error()+": ")
		if trimmed != msg {
			msg = trimmed
			continue
		}

		break
	}

	return render.Visible(msg)
}

func Write(w io.Writer, err error, noColor bool) {
	if err == nil {
		return
	}

	var custom CLIWritableError
	if errors.As(err, &custom) {
		custom.WriteCLI(w, noColor)
		return
	}

	label := "error:"
	color := render.Red

	switch {
	case errors.Is(err, ErrInternal):
		label = "internal error:"
		color = render.Red
	case errors.Is(err, ErrCommand):
		label = "failed:"
		color = render.Yellow
	case errors.Is(err, ErrConfig):
		label = "config error:"
		color = render.Red
	}

	_, _ = fmt.Fprintf(w, "%s %s\n", render.Paint(label, color, noColor), Message(err))

	if hint := Hint(err); hint != "" {
		_, _ = fmt.Fprintf(w, "%s %s\n", render.Paint("hint:", render.Gray, noColor), render.Wrap(hint, "      "))
	}
}

func passthroughWrappedError(format string, args ...any) error {
	if len(args) != 1 {
		return nil
	}

	err, ok := args[0].(error)
	if !ok || err == nil {
		return nil
	}

	switch format {
	case "%v", "%w", "%s":
		for _, kind := range [...]error{ErrCommand, ErrInternal, ErrConfig, ErrIssues} {
			if errors.Is(err, kind) {
				return err
			}
		}
	}

	return nil
}
