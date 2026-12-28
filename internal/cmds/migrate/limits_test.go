package migrate

import (
	"slices"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// differences returns the texts of what is not the same here.
func differences(r *answer) (texts []string) {
	for _, note := range r.Differences {
		if note.About != "exit code" {
			texts = append(texts, note.Text)
		}
	}

	return texts
}

func TestLimitsOfRevive(t *testing.T) {
	const (
		cognitive  = "the numbers here are those of gocognit, which are often higher"
		cyclomatic = "a default counts there, and not here"
		statements = "the statements of every function literal count here"
		density    = "it compares comments with statements there, and with lines here"
		strings    = "strings of tests, logs and formats do not count here"
		numbers    = "the numbers in the calls of its ignore-funcs count here"
	)

	for _, tt := range []struct {
		name, args string
		want       string
		notes      []string
	}{
		{"cognitive-complexity", ``, `{"max-cognitive-complexity":{"severity":"warn","max":7}}`, []string{cognitive}},
		{"cognitive-complexity", `[12]`, `{"max-cognitive-complexity":{"severity":"warn","max":12}}`, []string{cognitive}},
		{"cyclomatic", ``, `{"max-cyclomatic-complexity":{"severity":"warn","max":10}}`, []string{cyclomatic}},
		{"cyclomatic", `[3]`, `{"max-cyclomatic-complexity":{"severity":"warn","max":3}}`, []string{cyclomatic}},
		{"max-control-nesting", ``, `{"max-nesting":{"severity":"warn","max":5}}`, nil},
		{"max-control-nesting", `[2]`, `{"max-nesting":{"severity":"warn","max":2}}`, nil},
		{"function-result-limit", ``, `{"max-results":{"severity":"warn","max":3}}`, nil},
		{"function-result-limit", `[2]`, `{"max-results":{"severity":"warn","max":2}}`, nil},
		{"function-result-limit", `[0]`, `{"max-results":{"severity":"warn","max":1}}`, nil},
		{"max-public-structs", ``, `{"max-exported-structs":{"severity":"warn","max":5}}`, nil},
		{"max-public-structs", `[1]`, `{"max-exported-structs":{"severity":"warn","max":1}}`, nil},
		{
			"function-length", ``,
			`{"max-func-lines":{"severity":"warn","max":77},"max-func-statements":{"severity":"warn","max":50}}`, []string{statements},
		},
		{"function-length", `[0, 40]`, `{"max-func-lines":{"severity":"warn","max":42}}`, nil},
		{"function-length", `[30, 0]`, `{"max-func-statements":{"severity":"warn","max":30}}`, []string{statements}},
		{"file-length-limit", `[{ max = 80 }]`, `{"max-file-lines":{"severity":"warn","max":80}}`, nil},
		{
			"file-length-limit", `[{ max = 80, skipComments = true, skip-blank-lines = true }]`,
			`{"max-file-lines":{"severity":"warn","max":80,"skip":["comments","blank-lines"]}}`, nil,
		},
		{
			"file-length-limit", `[{ max = 80, skipComments = false, skipBlankLines = true }]`,
			`{"max-file-lines":{"severity":"warn","max":80,"skip":["blank-lines"]}}`, nil,
		},
		{"file-length-limit", ``, `{}`, nil}, // it checks nothing there either
		{"file-length-limit", `[{ max = 0, skipComments = true }]`, `{}`, nil},
		{"comments-density", `[15]`, `{"min-comment-density":{"severity":"warn","min":15}}`, []string{density}},
		{"comments-density", ``, `{}`, nil},
		{"imports-blocklist", ``, `{}`, nil},
		{"add-constant", ``, `{"no-magic-numbers":"warn","no-repeated-strings":{"severity":"warn","max":2}}`, []string{strings}},
		{
			"add-constant", `[{ maxLitCount = "4", allowStrs = '"","GET", "a, b",` + "`raw`" + `,x', allowInts = "0,1,2" }]`,
			`{"no-magic-numbers":{"severity":"warn","allow":[2]},"no-repeated-strings":{"severity":"warn","max":4,"allow":["GET","raw"]}}`,
			[]string{strings},
		},
		{
			"add-constant", `[{ max-lit-count = "0", ignoreFuncs = 'os\.*, ^fmt\.Errorf$' }]`,
			`{"no-magic-numbers":"warn","no-repeated-strings":{"severity":"warn","max":1,"allowIn":["os\\.*","^fmt\\.Errorf$"]}}`,
			[]string{numbers, strings},
		},
	} {
		t.Run(tt.name+" "+tt.args, func(t *testing.T) {
			content := "[rule.get-return]\n[rule." + tt.name + "]\n" // a config must have some rule
			if tt.args != "" {
				content += "arguments = " + tt.args + "\n"
			}

			r := migrated(t, content, Options{Path: "revive.toml"})
			delete(r.Config.Linter.Rules, "use-getter-return")

			if got := inline(t, r.Config.Linter.Rules); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}

			if got := differences(r); !slices.Equal(got, tt.notes) {
				t.Errorf("got the differences %q", got)
			}

			if len(r.Unmatched) > 0 {
				t.Errorf("unmatched: %v", r.Unmatched)
			}
		})
	}
}

// Rules that check nothing there are no reason to keep Revive.
func TestAllRulesOfRevive(t *testing.T) {
	r := migrated(t, "enableAllRules = true\n", Options{Path: "revive.toml"})

	for _, name := range []string{"comments-density", "file-length-limit", "imports-blocklist"} {
		if slices.Contains(r.Unmatched, "revive "+name) {
			t.Errorf("%s is among those to keep: %v", name, r.Unmatched)
		}
	}

	for _, name := range []string{"max-file-lines", "min-comment-density"} {
		if r.Config.Linter.Rules[name] != nil {
			t.Errorf("%s is on", name)
		}
	}

	if got := string(r.Config.Linter.Rules["max-func-statements"]); got != `{"severity":"warn","max":50}` {
		t.Errorf("max-func-statements is %s", got)
	}
}

func TestLimitsOfGolangci(t *testing.T) {
	const (
		cyclomatic = "a default counts there, and not here"
		statements = "the statements of every function literal count here"
		comments   = "comments do not count there, and count here"
	)

	for name, tt := range map[string]struct {
		linters  string
		rules    string
		override string
		notes    []string
	}{
		"gocognit": {
			`enable: [gocognit]`, `{"max-cognitive-complexity":{"severity":"error","max":30}}`, ``, nil,
		},
		"gocognit, its own limit": {
			`enable: [gocognit]
  settings: { gocognit: { min-complexity: 15 } }`,
			`{"max-cognitive-complexity":{"severity":"error","max":15}}`, ``, nil,
		},
		"gocyclo": {
			`enable: [gocyclo]`, `{"max-cyclomatic-complexity":{"severity":"error","max":30}}`, ``, nil,
		},
		"cyclop": {
			`enable: [cyclop]`, `{"max-cyclomatic-complexity":{"severity":"error","max":10}}`, ``, []string{cyclomatic},
		},
		"cyclop, all of it": {
			`enable: [cyclop]
  settings: { cyclop: { max-complexity: 12, package-average: 0.5, skip-tests: true } }`,
			`{"max-cyclomatic-complexity":{"severity":"error","max":12}}`,
			`{"files":["*_test.go"],"rules":{"max-cyclomatic-complexity":"off"}}`,
			[]string{"its package-average has no equivalent", cyclomatic},
		},
		"gocyclo and cyclop": {
			`enable: [gocyclo, cyclop]
  settings: { gocyclo: { min-complexity: 8 } }`,
			`{"max-cyclomatic-complexity":{"severity":"error","max":8}}`, ``, []string{cyclomatic},
		},
		"funlen": {
			`enable: [funlen]`,
			`{"max-func-lines":{"severity":"error","max":62},"max-func-statements":{"severity":"error","max":40}}`, ``,
			[]string{comments, statements},
		},
		"funlen, only statements": {
			`enable: [funlen]
  settings: { funlen: { lines: -1, statements: 50 } }`,
			`{"max-func-statements":{"severity":"error","max":50}}`, ``, []string{statements},
		},
		"funlen, no statements": {
			`enable: [funlen]
  settings: { funlen: { lines: 100, statements: -1, ignore-comments: false } }`,
			`{"max-func-lines":{"severity":"error","max":102}}`, ``, nil,
		},
		"gocritic": {
			`enable: [gocritic]
  settings: { gocritic: { disable-all: true, enabled-checks: [tooManyResultsChecker] } }`,
			`{"max-results":{"severity":"error","max":5}}`, ``, nil,
		},
		"gocritic, its own limit": {
			`enable: [gocritic]
  settings: { gocritic: { disable-all: true, enabled-checks: [tooManyResultsChecker], settings: { toomanyresultschecker: { maxResults: 2 } } } }`,
			`{"max-results":{"severity":"error","max":2}}`, ``, nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := migrated(t, "version: \"2\"\nlinters:\n  default: none\n  "+tt.linters+"\n", Options{Path: ".golangci.yml"}, "a.go", "a_test.go")

			if got := inline(t, r.Config.Linter.Rules); got != tt.rules {
				t.Errorf("got  %s\nwant %s", got, tt.rules)
			}

			override := ""
			for _, over := range r.Config.Linter.Overrides {
				override += string(over)
			}

			if override != tt.override {
				t.Errorf("got the overrides %s", override)
			}

			if got := differences(r); !slices.Equal(got, tt.notes) {
				t.Errorf("got the differences %q", got)
			}
		})
	}
}

// goconst counts fewer strings and nestif something else than levels, so both only come with --similar.
func TestSimilarLimits(t *testing.T) {
	for settings, want := range map[string]struct {
		rule  string
		notes []string
	}{
		``: {`{"severity":"error","max":2,"allowIn":["."]}`, nil},
		`{ min-occurrences: 5, ignore-calls: false }`: {`{"severity":"error","max":4}`, nil},
		`{ min-occurrences: 1, ignore-calls: false, ignore-functions: [log.Info, print] }`: {
			`{"severity":"error","max":1,"allowIn":["^log\\.Info$","^print$"]}`, nil,
		},
		`{ exclude-types: [Case], ignore-string-values: ["^a"], min-len: 5 }`: {
			`{"severity":"error","max":2}`,
			[]string{"its min-len and its patterns of strings have no equivalent"},
		},
		`{ exclude-types: [assignment, call], min-len: 3 }`: {`{"severity":"error","max":2,"allowIn":["."]}`, nil},
	} {
		content := "version: \"2\"\nlinters:\n  default: none\n  enable: [goconst, nestif]\n"
		if settings != "" {
			content += "  settings: { goconst: " + settings + " }\n"
		}

		r := migrated(t, content, Options{Path: ".golangci.yml", Similar: true})

		if got := string(r.Config.Linter.Rules["no-repeated-strings"]); got != want.rule {
			t.Errorf("%s: got %s", settings, got)
		}

		if got := string(r.Config.Linter.Rules["max-nesting"]); got != `"error"` {
			t.Errorf("max-nesting is %s", got)
		}

		if got := differences(r); !slices.Equal(got, want.notes) {
			t.Errorf("%s: got the differences %q", settings, got)
		}
	}

	r := migrated(t, "version: \"2\"\nlinters: { default: none, enable: [lll, goconst, nestif] }\n", Options{Path: ".golangci.yml"})
	if got := inline(t, r.Config.Linter.Rules); got != `{"max-line-length":{"severity":"error","max":120}}` || len(r.Similar) != 2 {
		t.Errorf("without --similar: got %s and the similar %v", got, r.Similar)
	}
}

// What two linters say of the same rule adds up to the stricter one.
func TestStrictestLimits(t *testing.T) {
	a := rules.RuleConfig{Min: limit(10), Max: limit(9), Skip: []string{"comments", "blank-lines"}, AllowIn: []string{"a", "b"}}
	b := rules.RuleConfig{Min: limit(20), Max: limit(5), Skip: []string{"blank-lines"}, AllowIn: []string{"b", "c"}}

	for _, got := range []rules.RuleConfig{strictest(a, b), strictest(b, a)} {
		if *got.Min != 20 || *got.Max != 5 || !slices.Equal(got.Skip, []string{"blank-lines"}) || !slices.Equal(got.AllowIn, []string{"b"}) {
			t.Errorf("got %+v", got)
		}
	}

	for _, got := range []rules.RuleConfig{strictest(a, rules.RuleConfig{}), strictest(rules.RuleConfig{}, a)} {
		if got.Min == nil || got.Skip != nil || got.AllowIn != nil {
			t.Errorf("got %+v", got)
		}
	}
}

// goconst needs the types of the code since version 2, so the fast linters have it no more.
func TestFastLimits(t *testing.T) {
	for content, want := range map[string]bool{
		"linters: { enable-all: true, fast: true }\n":  true,
		"version: \"2\"\nlinters: { default: fast }\n": false,
	} {
		r := migrated(t, content, Options{Path: ".golangci.yml"})

		from := map[string]bool{}
		for _, match := range slices.Concat(r.Rules, r.Similar) {
			from[match.From] = true
		}

		if !from["cyclop"] || !from["funlen"] || !from["gocognit"] || !from["gocyclo"] || !from["nestif"] || from["goconst"] != want {
			t.Errorf("%s: got %v", content, from)
		}
	}
}
