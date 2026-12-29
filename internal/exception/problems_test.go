package exception

import (
	"errors"
	"strings"
	"testing"
)

func TestUnchecked(t *testing.T) {
	t.Parallel()

	one := []Problem{{Path: "a/serenity.json", Line: 1, Column: 2, Message: "wrong"}}
	two := append(one, Problem{Path: "b", Message: "too"})

	for _, c := range []struct {
		folders  string
		problems []Problem
		want     string
	}{
		{"a", one, "a was not checked"},
		{"a", two, "a was not checked"},
		{"a b", one, "a and b were not checked"},
		{"a b c", two, "a, b and c were not checked"},
		{"a b c d", two, "a, b, c and d were not checked"},
		{"a b c d e", two, "a, b, c and 2 more folders were not checked"},
		{"a b c d e f", one, "a, b, c and 3 more folders were not checked"},
	} {
		folders := strings.Fields(c.folders)
		err := Unchecked(folders, c.problems)

		title, rest, _ := strings.Cut(err.Error(), "\n")
		if title != c.want || strings.Count(rest, "\n")+1 != len(c.problems) {
			t.Errorf("%s: got %q, want %q and a line for each problem", c.folders, err, c.want)
		}

		if !errors.Is(err, ErrConfig) || len(Problems(err)) != len(c.problems) {
			t.Errorf("%s: %q is not a config error with all the problems", c.folders, err)
		}

		if got := strings.Join(folders, " "); got != c.folders {
			t.Errorf("the folders are now %q, want them as they were: %q", got, c.folders)
		}
	}

	// It is about a config as long as one of them has a problem.
	err := Unchecked([]string{"b"}, two[1:])
	if got := err.Error(); got != "b was not checked\n  b: too" || !errors.Is(err, ErrCommand) || errors.Is(err, ErrConfig) {
		t.Errorf("got %q, want a line without a position, and no config error", got)
	}

	if err := Unchecked([]string{"a"}, nil); err != nil {
		t.Errorf("got %q without problems, want no error", err)
	}
}
