package check

import (
	"path/filepath"
	"strings"
	"testing"
)

// The count of suppressed issues is the same from the cache, with one worker and after fixes, and
// absent when a limit cut the run.
func TestSummaryCountsSuppressedIssues(t *testing.T) {
	const (
		rule   = `"linter":{"rules":{"recommended":false,"style":{"preferIncDec":"warn"}}}`
		source = "package a\n\n// @serenity-ignore prefer-inc-dec: x\nfunc F(n int) int {\n\tn += 1\n\tn -= 1\n\n\treturn n\n}\n\n" +
			"func G(n int) int {\n\tn += 1\n\n\treturn n\n}\n"
	)

	dir := t.TempDir()
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())
	writeFile(t, filepath.Join(dir, "serenity.json"), `{`+rule+`}`)
	writeFile(t, filepath.Join(dir, "one.json"), `{"performance":{"caching":false,"threads":1},`+rule+`}`)
	writeFile(t, filepath.Join(dir, "limit.json"), `{`+strings.Replace(rule, `{"rules"`, `{"issues":{"max":1},"rules"`, 1)+`}`)

	for _, name := range []string{"a.go", "b/b.go", "c/c.go"} {
		writeFile(t, filepath.Join(dir, name), source)
	}

	for _, tt := range []struct {
		name string
		opts CheckOptions
		want string
	}{
		{"cold", CheckOptions{}, `"suppressed":6,"failOn"`},
		{"cached", CheckOptions{}, `"suppressed":6,"failOn"`},
		{"one worker", CheckOptions{ConfigPath: "one.json"}, `"suppressed":6,"failOn"`},
		{"limit", CheckOptions{ConfigPath: "limit.json"}, `"fixed":0,"failOn"`},
		{"fixes", CheckOptions{Write: true}, `"fixed":3,"fixPasses":1,"suppressed":6,"failOn"`},
		{"fixed", CheckOptions{}, `"total":0,"errors":0,"warnings":0,"infos":0,"fixable":0,"unsafeFixable":0,"fixed":0,"suppressed":6`},
	} {
		tt.opts.Formats = []string{"json", "pretty"}

		stdout, stderr, _ := runCheck(t, dir, &tt.opts)
		if !strings.Contains(stdout, tt.want) {
			t.Errorf("%s: want %s in\n%s", tt.name, tt.want, stdout)
		}

		if tt.name == "limit" && strings.Contains(stderr, "suppressed") {
			t.Errorf("%s: a limited run counts suppressed issues: %s", tt.name, stderr)
		}
	}

	writeFile(t, filepath.Join(dir, "a.go"), source)

	_, _, err := runCheck(t, dir, &CheckOptions{})
	if err == nil || !strings.Contains(err.Error(), "1 issue found (1 warning; 6 suppressed)") {
		t.Errorf("got the summary %v", err)
	}
}
