package naming

import (
	"regexp"
	"testing"
)

// The table shortcut must agree with the regexp on every name, and must not be taken for
// patterns it cannot express.
func TestNamePatternAgreesWithRegexp(t *testing.T) {
	t.Parallel()

	names := []string{"", "A", "a", "Name", "name9", "HTTP_Server", "Ação", "Éa", "a\n", "\n", "9a", "_", "Zz"}

	for _, tc := range []struct {
		pattern string
		table   bool
	}{
		{"^[A-Z][A-Za-z0-9]*$", true},
		{"^[a-z][a-z0-9]*$", true},
		{"^[a-z][^_]*$", false},
		{`^\p{Lu}[a-z]*$`, false},
		{"^[A-Z][a-z]+$", false},
		{"(?m)^[A-Z][a-z]*$", false},
		{"(?i)^[a-j][a-j]*$", true},
		{"[A-Z][a-z]*", false},
		{"^Get", false},
		{"", false},
	} {
		p, err := compilePattern(tc.pattern)
		if err != nil {
			t.Fatal(err)
		}

		if got := p.first != nil; got != tc.table {
			t.Errorf("%q: uses the table: %v, want %v", tc.pattern, got, tc.table)
		}

		re := regexp.MustCompile(tc.pattern)
		for _, name := range names {
			if got, want := p.match(name), re.MatchString(name); got != want {
				t.Errorf("%q on %q: got %v, want %v", tc.pattern, name, got, want)
			}
		}
	}
}
