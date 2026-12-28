package exception

import (
	"bytes"
	"errors"
	"fmt"
	"testing"
)

func TestInternalErrorPassthroughKeepsExistingKind(t *testing.T) {
	t.Parallel()

	original := CommandError("found 2 warnings")
	wrapped := InternalError("%v", original)

	if !errors.Is(wrapped, ErrCommand) {
		t.Fatalf("expected command error to be preserved, got %v", wrapped)
	}

	if errors.Is(wrapped, ErrInternal) {
		t.Fatalf("did not expect internal error wrapping, got %v", wrapped)
	}
}

func TestMessageStripsNestedPrefixes(t *testing.T) {
	t.Parallel()

	err := InternalError("%w", InternalError("could not read config"))

	if got := Message(err); got != "could not read config" {
		t.Fatalf("expected stripped message, got %q", got)
	}
}

func TestWriteFormatsCommandError(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	Write(&buf, CommandError("found 3 warnings"), true)

	if got := buf.String(); got != "failed: found 3 warnings\n" {
		t.Fatalf("unexpected rendered command error: %q", got)
	}
}

func TestWriteFormatsInternalError(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	Write(&buf, InternalError("could not parse config file %q", "serenity.json"), true)

	if got := buf.String(); got != "internal error: could not parse config file \"serenity.json\"\n" {
		t.Fatalf("unexpected rendered internal error: %q", got)
	}
}

func TestExitCodesAndKinds(t *testing.T) {
	t.Parallel()

	cases := []struct {
		err  error
		code int
		kind string
	}{
		{nil, ExitOK, ""},
		{CommandError("bad flag"), ExitUsage, "usage"},
		{ConfigError("bad config"), ExitUsage, "config"},
		{InternalError("boom"), ExitInternal, "internal"},
		{fmt.Errorf("wrapped: %w", ErrIssues), ExitIssues, "issues"},
		{WithHint(ConfigError("bad config"), "fix it"), ExitUsage, "config"},
	}

	for _, c := range cases {
		if got := ExitCode(c.err); got != c.code {
			t.Fatalf("ExitCode(%v) = %d, want %d", c.err, got, c.code)
		}

		if got := Kind(c.err); got != c.kind {
			t.Fatalf("Kind(%v) = %q, want %q", c.err, got, c.kind)
		}
	}
}

func TestWriteIncludesHint(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	err := ConfigError("config file %q does not exist", "x.json")
	Write(&buf, WithHint(err, "run serenity init to create one, or drop --config to use the recommended preset"), true)

	want := "config error: config file \"x.json\" does not exist\n" +
		"hint: run serenity init to create one, or drop --config to\n      use the recommended preset\n"
	if got := buf.String(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
