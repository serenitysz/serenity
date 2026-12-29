package exception

import (
	"errors"
	"strings"
	"testing"
)

func TestUnchecked(t *testing.T) {
	t.Parallel()

	one := []Problem{{Path: "a/serenity.json", Line: 1, Column: 2, Message: "wrong"}}
	two := append(one, Problem{Path: "b/serenity.json", Line: 3, Column: 4, Message: "too"})

	for _, c := range []struct {
		folders  string
		problems []Problem
		want     string
	}{
		{"a", one, "a was not checked: a problem in its config"},
		{"a", two, "a was not checked: 2 problems in its config"},
		{"a b", one, "a and b were not checked: a problem in their configs"},
		{"a b c", two, "a, b and c were not checked: 2 problems in their configs"},
		{"a b c d", two, "a, b, c and d were not checked: 2 problems in their configs"},
		{"a b c d e", two, "a, b, c and 2 more folders were not checked: 2 problems in their configs"},
		{"a b c d e f", one, "a, b, c and 3 more folders were not checked: a problem in their configs"},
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

	if err := Unchecked([]string{"a"}, nil); err != nil {
		t.Errorf("got %q without problems, want no error", err)
	}
}
