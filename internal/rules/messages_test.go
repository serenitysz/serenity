package rules

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFormatMessageUsesReadableTemplates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		issue Issue
		want  string
	}{
		{
			name:  "max params",
			issue: Issue{ID: MaxParamsID, ArgStr1: "Handle", ArgInt1: 5, ArgInt2: 7},
			want:  "function \"Handle\" has 7 parameters; limit is 5",
		},
		{
			name:  "max line length",
			issue: Issue{ID: MaxLineLengthID, ArgInt1: 100, ArgInt2: 188},
			want:  "line has 188 characters; limit is 100",
		},
		{
			name:  "context first param",
			issue: Issue{ID: UseContextFirstID, ArgStr1: PackContext2("ctx", "Handle"), ArgInt1: 2},
			want:  "parameter \"ctx\" in function \"Handle\" has type context.Context and must be the first parameter",
		},
		{
			name:  "slice capacity target",
			issue: Issue{ID: UseSliceCapacityID, ArgStr1: PackContext2("buf", "Handle")},
			want:  "provide slice capacity when initializing \"buf\" in function \"Handle\"",
		},
		{
			name:  "ambiguous return",
			issue: Issue{ID: NoAmbiguousReturnsID, ArgStr1: PackContext2("Read", "string"), ArgInt1: 3, ArgInt2: 1},
			want:  "function \"Read\" returns 3 unnamed values of type \"string\"; limit is 1",
		},
		{
			name:  "exported identifier rule",
			issue: Issue{ID: UseExportedNamePatternID, ArgStr1: PackContext2("type", "Widget")},
			want:  "exported type \"Widget\" does not match the configured naming pattern",
		},
		{
			name:  "backward compatible exported identifier rule",
			issue: Issue{ID: UseExportedNamePatternID, ArgStr1: "Widget"},
			want:  "exported identifier \"Widget\" does not match the configured naming pattern",
		},
		{
			name:  "use error string format",
			issue: Issue{ID: UseErrorStringFormatID, ArgStr1: PackContext2("Bad.", "Create")},
			want:  "error message \"Bad.\" in function \"Create\" should start with a lowercase letter and should not end with punctuation",
		},
		{
			name:  "use inc dec",
			issue: Issue{ID: UseIncDecID, ArgStr1: PackContext2("count", "Handle")},
			want:  "use ++ or -- instead of += 1 or -= 1 for \"count\" in function \"Handle\"",
		},
		{
			name:  "unknown rule",
			issue: Issue{ID: 65535},
			want:  "unknown rule (id 65535)",
		},
	}

	for _, tt := range tests {
		tt := tt

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := FormatMessage(tt.issue); got != tt.want {
				t.Fatalf("unexpected message: got %q want %q", got, tt.want)
			}
		})
	}
}

// The README lists every rule.
func TestReadmeHasEveryRule(t *testing.T) {
	t.Parallel()

	readme, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range LintRules() {
		if !strings.Contains(string(readme), "<td><code>"+name+"</code></td>") {
			t.Errorf("the rules table of README.md does not have %s", name)
		}
	}
}

// Each rule of another linter has only one that takes its place, by its whole name or the last word.
func TestReplacing(t *testing.T) {
	t.Parallel()

	for i := range registry {
		meta := &registry[i]

		for i, other := range slices.Concat(meta.Same, meta.Similar) {
			for _, name := range []string{other, strings.ToUpper(other), other[strings.LastIndexByte(other, ' ')+1:]} {
				if rule, same := Replacing(name); rule != meta || same != (i < len(meta.Same)) {
					t.Errorf("%s of %s: got %+v, %t", name, meta.Name, rule, same)
				}
			}
		}
	}

	for _, name := range []string{"", "revive", "staticcheck", "gosec", "max-params"} {
		if rule, _ := Replacing(name); rule != nil {
			t.Errorf("%q: got %s", name, rule.Name)
		}
	}
}
