package render

import "testing"

func TestDetectColor(t *testing.T) {
	t.Parallel()

	cases := []struct {
		force, noColor string
		terminal, want bool
	}{
		{"", "", true, true},
		{"", "", false, false},
		{"", "1", true, false},
		{"1", "1", false, true},
		{"0", "", false, false},
		{"false", "", true, true},
	}

	for _, c := range cases {
		if got := detectColor(c.force, c.noColor, c.terminal); got != c.want {
			t.Fatalf("detectColor(%q, %q, %v) = %v, want %v", c.force, c.noColor, c.terminal, got, c.want)
		}
	}
}
