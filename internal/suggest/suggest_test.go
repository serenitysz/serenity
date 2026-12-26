package suggest

import "testing"

func TestClosest(t *testing.T) {
	t.Parallel()

	severities := []string{"error", "warn", "info", "off"}
	keys := []string{"noMagicNumbers", "maxParams", "maxFuncLines", "maxLineLength", "use"}

	for _, tt := range []struct {
		name       string
		candidates []string
		want       string
	}{
		{"warning", severities, "warn"},
		{"WARN", severities, "warn"},
		{"eror", severities, "error"},
		{"err", severities, "error"},
		{"information", severities, "info"},
		{"on", severities, ""},
		{"critical", severities, ""},
		{"", severities, ""},
		{"maxFuncLine", keys, "maxFuncLines"},
		{"max_func_lines", keys, "maxFuncLines"},
		{"no-magic-numbers", keys, "noMagicNumbers"},
		{"maxPramas", keys, "maxParams"},
		{"maxLine", keys, "maxLineLength"},
		{"useless", keys, "use"},
		{"emptyBlock", keys, ""},
		{"jsn", []string{"pretty", "concise", "json", "sarif"}, "json"},
		{"jsno", []string{"pretty", "concise", "json", "sarif"}, "json"},
		{"é", severities, ""},
	} {
		if got := Closest(tt.name, tt.candidates); got != tt.want {
			t.Errorf("Closest(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}
