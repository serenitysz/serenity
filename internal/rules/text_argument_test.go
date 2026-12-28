package rules

import (
	"slices"
	"testing"
)

func TestParseTextArguments(t *testing.T) {
	t.Parallel()

	for in, want := range map[string][]TextArgument{
		"panic":                        {{Func: "panic"}},
		"fmt.Errorf":                   {{Of: "fmt", Func: "Errorf"}},
		"fmt.Errorf[0]":                {{Of: "fmt", Func: "Errorf"}},
		" errors.New ,\tfmt.Errorf[1]": {{Of: "errors", Func: "New"}, {Of: "fmt", Func: "Errorf", Index: 1}},
		"core.WriteError[1].Message":   {{"core", "WriteError", 1, "Message"}},
		"log[12].text_2, s2.F_":        {{Func: "log", Index: 12, Field: "text_2"}, {Of: "s2", Func: "F_"}},
		"preço.Novo[0].Título":         {{Of: "preço", Func: "Novo", Field: "Título"}},
	} {
		if got, err := ParseTextArguments(in); err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: got %+v (%v), want %+v", in, got, err, want)
		}
	}

	for _, in := range []string{
		"", ",", "panic,", ", panic", "a b", "a..b", "a.", ".a", "a.b.c", "1a", "a-b", "(a).b", "a()", "x/a.b", "*",
		"a[", "a]", "a[]", "a[-1]", "a[x]", "a[100]", "a[0", "a[0].", "a[0]b", "a[0][1]", "a[0].b.c", "a[0].1", "a.b\nc",
	} {
		if got, err := ParseTextArguments(in); err == nil {
			t.Errorf("%q: got %+v, want an error", in, got)
		}
	}
}
