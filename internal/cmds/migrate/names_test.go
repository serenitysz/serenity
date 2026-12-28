package migrate

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

func TestNamesOfRevive(t *testing.T) {
	const (
		extra   = `"api","helpers","miscellaneous","models","shared","utilities"`
		usual   = `"no-std-package-names":"warn","no-vague-package-names":{"severity":"warn","allow":[` + extra + `]},`
		capital = "names such as Close and close are fine here"
		code    = "code that is commented out is fine here"
		once    = "a package has one issue here, and one for each file there"
		short   = "names of one or two letters, such as B and X1, are fine here"
		header  = "the pattern also sees the // and the line ends here, so one for several lines must have them"
	)

	for _, tt := range []struct {
		name, args string
		want       string
		notes      []string
	}{
		{"import-shadowing", ``, `{"no-import-shadowing":"warn"}`, nil},
		{"confusing-naming", ``, `{"no-confusing-names":"warn"}`, []string{capital}},
		{"epoch-naming", ``, `{"use-epoch-unit-suffix":"warn"}`, nil},
		{"unexported-naming", ``, `{"use-lowercase-locals":"warn"}`, []string{short}},

		{"filename-format", ``, `{"use-file-name-pattern":"warn"}`, nil},
		{"filename-format", `['^[a-z_]+\.go$']`, `{"use-file-name-pattern":{"severity":"warn","pattern":"^[a-z_]+\\.go$"}}`, nil},

		{"package-directory-mismatch", ``, `{"use-matching-package-name":"warn"}`, []string{once}},
		{"package-directory-mismatch", `[{ ignoreDirectories = [] }]`, `{"use-matching-package-name":"warn"}`, []string{once}},
		{
			"package-directory-mismatch", `[{ ignore-directories = ["testcases", "internal/gen"] }]`,
			`{"use-matching-package-name":{"severity":"warn","allow":["testcases","internal/gen"]}}`, []string{once},
		},

		{"comment-spacings", ``, `{"use-comment-spacing":"warn"}`, []string{code}},
		{
			"comment-spacings", `["mypragma:", "+optional"]`,
			`{"use-comment-spacing":{"severity":"warn","allow":["mypragma:","+optional"]}}`, []string{code},
		},

		{"file-header", ``, `{}`, nil}, // it checks nothing there either
		{"file-header", `[""]`, `{}`, nil},
		{"file-header", `["Copyright 2\\d+"]`, `{"use-file-header":{"severity":"warn","pattern":"Copyright 2\\d+"}}`, []string{header}},
		{"file-header", `["^ Copyright$"]`, `{"use-file-header":{"severity":"warn","pattern":"^(//|/\\*) Copyright$"}}`, []string{header}},
		{"file-header", `['(?i)^\s*mit']`, `{"use-file-header":{"severity":"warn","pattern":"(?i)^(//|/\\*)\\s*mit"}}`, []string{header}},

		{"package-naming", ``, `{` + usual + `"use-package-name-format":"warn"}`, nil},
		{"package-naming", `[{ skip-convention-name-check = false }]`, `{` + usual + `"use-package-name-format":"warn"}`, nil},
		{
			"package-naming", `[{ convention-name-check-regex = "^[a-z]+$" }]`,
			`{` + usual + `"use-package-name-format":{"severity":"warn","pattern":"^[a-z]+$"}}`, nil,
		},
		{
			"package-naming", `[{ skipConventionNameCheck = true, skipCollisionWithCommonStd = true, checkExtraBadName = true }]`,
			`{"no-vague-package-names":"warn"}`, nil,
		},
		{
			"package-naming", `[{ skipConventionNameCheck = true, checkCollisionWithAllStd = true, skipDefaultBadNameCheck = true, skipTopLevelCheck = true }]`,
			`{"no-std-package-names":{"severity":"warn","kinds":["common","other"]}}`, nil,
		},
		{ // names of the user count although the usual ones do not
			"package-naming",
			`[{ skipConventionNameCheck = true, skipCollisionWithCommonStd = true, skipDefaultBadNameCheck = true, skipTopLevelCheck = true, userDefinedBadNames = ["Lib", "Misc", "api"] }]`,
			`{"no-vague-package-names":{"severity":"warn","allow":["helpers","miscellaneous","models","shared","utilities","common","interfaces","types","util","utils","pkg"],"words":["Lib","Misc","api"]}}`,
			nil,
		},

		// Its options about packages do nothing since Revive has package-naming.
		{"var-naming", `[[], [], [{ skipPackageNameChecks = false, extraBadPackageNames = ["lib"] }]]`, `{"use-go-naming":"warn","use-initialisms":"warn"}`, nil},
	} {
		t.Run(tt.name+" "+tt.args, func(t *testing.T) {
			content := "warningCode = 1\n[rule.get-return]\n[rule." + tt.name + "]\n" // a config must have some rule
			if tt.args != "" {
				content += "arguments = " + tt.args + "\n"
			}

			r := migrated(t, content, Options{Path: "revive.toml"})
			delete(r.Config.Linter.Rules, "use-getter-return")

			if got := inline(t, r.Config.Linter.Rules); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}

			var notes []string
			for _, note := range r.Differences {
				notes = append(notes, note.Text)
			}

			if !slices.Equal(notes, tt.notes) {
				t.Errorf("got the differences %q", notes)
			}

			if len(r.Unmatched) > 0 {
				t.Errorf("unmatched: %q", r.Unmatched)
			}
		})
	}
}

func TestNamesOfGolangci(t *testing.T) {
	const (
		anyYear   = "any year is fine here, and not only the current one"
		code      = "code that is commented out is fine here"
		header    = "the pattern also sees the // and the line ends here, so one for several lines must have them"
		variables = "it looks at variables too here"
		others    = "defaultCaseOrder, dupBranchBody, dupCase, dupSubExpr, exitAfterDefer, singleCaseSwitch" // the usual checks about other things
	)

	for name, tt := range map[string]struct {
		linters   string
		rules     string
		notes     []string
		unmatched []string
	}{
		"goheader, no template": {`enable: [goheader]`, `{}`, nil, nil},
		"goheader, a file": {
			`enable: [goheader]
  settings: { goheader: { template-path: header.txt } }`,
			`{}`, []string{"its template is in a file: write it as the pattern of use-file-header"}, []string{"goheader"},
		},
		"goheader": {
			`enable: [goheader]
  settings: { goheader: { template: "Copyright (c) Acme" } }`,
			`{"use-file-header":{"severity":"error","pattern":"^(//|/\\*)? ?Copyright \\(c\\) Acme"}}`, nil, nil,
		},
		"goheader, values": {
			`enable: [goheader]
  settings:
    goheader:
      values:
        const: { COMPANY: "{{ Name }} Inc.", name: Acme }
        regexp: { author: "Ann|Bob" }
      template: |-
        {{ YEAR-RANGE }} {{ company }}, {{AUTHOR}}

        No {{ thing }}.`,
			`{"use-file-header":{"severity":"error","pattern":"^(//|/\\*)? ?(\\d{4}-)?\\d{4} Acme Inc\\., (Ann|Bob)\\n(// ?)?\\n(// ?)?No \\{\\{ thing \\}\\}\\."}}`,
			[]string{anyYear}, nil,
		},
		"goheader, its own year": {
			`enable: [goheader]
  settings: { goheader: { values: { const: { year: "2020" } }, template: "Copyright {{ YEAR }}" } }`,
			`{"use-file-header":{"severity":"error","pattern":"^(//|/\\*)? ?Copyright 2020"}}`, nil, nil,
		},
		"goheader and revive": { // the first pattern stays, as one cannot be both
			`enable: [goheader, revive]
  settings: { goheader: { template: Acme }, revive: { rules: [{ name: file-header, arguments: [Copyright] }] } }`,
			`{"use-file-header":{"severity":"error","pattern":"^(//|/\\*)? ?Acme"}}`, []string{header}, nil,
		},
		"goheader, turned off": {
			`enable: [goheader]
  disable: [goheader]
  settings: { goheader: { template: Acme } }`,
			`{}`, nil, nil,
		},
		"gocritic": {
			`enable: [gocritic]
  settings: { gocritic: { disabled-checks: [` + others + `] } }`,
			`{"use-comment-spacing":"error","use-lowercase-locals":"error"}`, []string{variables, code}, []string{"gocritic"},
		},
		"gocritic, by name": {
			`enable: [gocritic]
  settings: { gocritic: { disable-all: true, enabled-checks: [importShadow] } }`,
			`{"no-import-shadowing":"error"}`, nil, []string{"gocritic"},
		},
		"gocritic, not by name": {
			`enable: [gocritic]
  settings: { gocritic: { enabled-checks: [importShadow], disabled-checks: [captLocal, commentFormatting, ` + others + `] } }`,
			`{"no-import-shadowing":"error"}`, nil, []string{"gocritic"},
		},
		// ST1003 looks at packages with the usual format, and a pattern says more than that.
		"staticcheck and revive": {
			`enable: [staticcheck, revive]
  settings:
    staticcheck: { checks: [ST1003] }
    revive: { rules: [{ name: package-naming, arguments: [{ skipCollisionWithCommonStd: true, skipDefaultBadNameCheck: true, skipTopLevelCheck: true, conventionNameCheckRegex: "^[a-z]+$" }] }] }`,
			`{"use-go-naming":"error","use-initialisms":{"severity":"error","allow":["IDS","LHS","RHS"],"words":["GID","SIP","RTP","AMQP","DB","TS"]},` +
				`"use-package-name-format":{"severity":"error","pattern":"^[a-z]+$"}}`, nil, []string{"staticcheck"},
		},
		"exclusions by text": {
			`enable: [revive]
  settings: { revive: { rules: [{ name: comment-spacings }, { name: file-header, arguments: [Acme] }, { name: import-shadowing }] } }
  exclusions:
    rules:
      - { text: "comment-spacings: no space", linters: [revive] }
      - { text: "doesn't have an appropriate header", linters: [revive] }`,
			`{"no-import-shadowing":"error"}`, nil, nil, // and nothing about the two that are off
		},
	} {
		t.Run(name, func(t *testing.T) {
			// A config must have some rule that is here, so all have lll.
			linters := strings.Replace(tt.linters, "enable: [", "enable: [lll, ", 1)
			r := migrated(t, "version: \"2\"\nlinters:\n  default: none\n  "+linters+"\n", Options{Path: ".golangci.yml"}, "a.go")
			delete(r.Config.Linter.Rules, "max-line-length")

			if got := inline(t, r.Config.Linter.Rules); got != tt.rules {
				t.Errorf("got  %s\nwant %s", got, tt.rules)
			}

			var notes []string
			for _, note := range r.Differences {
				notes = append(notes, note.Text)
			}

			if !slices.Equal(notes, tt.notes) {
				t.Errorf("got the differences %q", notes)
			}

			if !slices.Equal(r.Unmatched, tt.unmatched) {
				t.Errorf("unmatched: %q", r.Unmatched)
			}
		})
	}
}

// The pattern for a template of goheader accepts the headers that it does. use-file-header reads one so
// that ^ is the start of any line.
func TestPatternOfGoheader(t *testing.T) {
	for template, want := range map[string]string{
		"Acme":              `pattern ^(//|/\*)? ?Acme`,
		"Acme\n\nMIT\n":     "pattern of 3 lines",
		"{{ thing }}\nAcme": "pattern of 2 lines",
	} {
		s := &golangciSettings{}
		s.Goheader.Template = template

		it := &item{set: rules.RuleConfig{Pattern: (&plan{}).headerPattern("goheader", s)}}
		if got := it.about(); !slices.Equal(got, []string{want}) {
			t.Errorf("%q: got %q, want %q", template, got, want)
		}
	}

	s := &golangciSettings{}
	s.Goheader.Values.Const = map[string]string{"COMPANY": "Acme (US)"}
	s.Goheader.Template = "Copyright {{YEAR-RANGE}} {{ Company }}\n\nMIT license\n"

	pattern := regexp.MustCompile("(?m)" + (&plan{}).headerPattern("goheader", s))

	for text, want := range map[string]bool{
		"// Copyright 2026 Acme (US)\n//\n// MIT license\n\n":                          true,
		"// Copyright 2019-2026 Acme (US)\n//\n// MIT license\n\n// Package a is a.\n": true,
		"/*\nCopyright 2026 Acme (US)\n\nMIT license\n*/\n\n":                          true,
		"/* Copyright 2026 Acme (US)\n\nMIT license */\n":                              true,
		"//go:build linux\n\n// Copyright 2026 Acme (US)\n//\n// MIT license\n":        true,
		"":                              false,
		"// Copyright 2026 Acme (US)\n": false,
		"// Copyright 2026 Acme (US)\n// MIT license\n":                false,
		"// Copyright 2026 Acme US\n//\n// MIT license\n":              false,
		"// Copyright 26 Acme (US)\n//\n// MIT license\n":              false,
		"// This is no Copyright 2026 Acme (US)\n//\n// MIT license\n": false,
	} {
		if got := pattern.MatchString(text); got != want {
			t.Errorf("%q: got %t with %s", text, got, pattern)
		}
	}
}
