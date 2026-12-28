package migrate

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

// migrated runs the command on a config in a project with some files, and returns what it answers. The
// config that it creates must be one that Serenity reads.
func migrated(t *testing.T, content string, opts Options, files ...string) *answer {
	t.Helper()
	t.Chdir(t.TempDir())
	writeFiles(t, ".", files...)

	if err := os.WriteFile(opts.Path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder

	opts.Format = "json"
	if opts.Preset == "" {
		opts.Preset = "none"
	}

	if err := Run(&out, nil, opts); err != nil {
		t.Fatalf("%v (hint %q)", err, exception.Hint(err))
	}

	if data, _ := os.ReadFile(opts.Path); string(data) != content {
		t.Errorf("%s changed", opts.Path)
	}

	r := &answer{}
	if err := json.Unmarshal([]byte(out.String()), r); err != nil {
		t.Fatal(err)
	}

	if _, err := config.Read("serenity.json"); err != nil || !r.Written {
		t.Errorf("serenity.json is no config: %v", err)
	}

	return r
}

// answer is the JSON document, with the parts of the config as they are written.
type answer struct {
	Linter, From, Output string
	Written              bool
	Config               struct {
		Linter struct {
			Preset    string
			Rules     map[string]json.RawMessage
			Overrides []json.RawMessage
		}
		Files, Issues json.RawMessage
	}
	Rules, Similar  []match
	Differences     []note
	Unmatched       []string
	OthersUnmatched bool
}

// inline returns a part of the document on one line.
func inline(t *testing.T, value any) string {
	t.Helper()

	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func TestReviveRules(t *testing.T) {
	for _, tt := range []struct {
		name, args string
		want       string // the rule and its settings, or "" when there is no such rule here
		note       string
	}{
		{"argument-limit", ``, `{"max-params":{"severity":"warn","max":8}}`, ""},
		{"argument-limit", `arguments = [4]`, `{"max-params":{"severity":"warn","max":4}}`, ""},
		{"argument-limit", `arguments = [0]`, `{"max-params":{"severity":"warn","max":1}}`, ""},
		{"argument-limit", `arguments = [4]` + "\n" + `severity = "error"`, `{"max-params":{"severity":"error","max":4}}`, ""},
		{"line-length-limit", ``, `{"max-line-length":{"severity":"warn","max":80,"tabWidth":4}}`, ""},
		{"line-length-limit", `arguments = [{ max = 100, excludes = ["^//"] }]`, `{"max-line-length":{"severity":"warn","max":100,"tabWidth":4,"allow":["^//"]}}`, ""},
		{
			"add-constant", `arguments = [{ allowInts = "0,1,10,0x10,2", allow-floats = "0.0,1.5" }]`,
			`{"no-magic-numbers":{"severity":"warn","allow":[1.5,2,10,16]},"no-repeated-strings":{"severity":"warn","max":2}}`,
			"strings of tests, logs and formats do not count here",
		},
		{"bare-return", ``, `{"no-bare-returns":"warn"}`, ""},
		{"bool-literal-in-expr", ``, `{"no-bool-literal-compare":"warn"}`, "it also finds true and false next to"},
		{"confusing-results", ``, `{"no-ambiguous-returns":"warn"}`, ""},
		{"context-as-argument", ``, `{"use-context-first":"warn"}`, ""},
		{"context-as-argument", `arguments = [{ allowTypesBefore = "*testing.T,*app.Test" }]`, `{"use-context-first":{"severity":"warn","allow":["*app.Test"]}}`, ""},
		{"defer", ``, `{"no-defer-in-loop":"warn","no-deferred-call-chains":"warn","no-exit-after-defer":"warn","no-recover-outside-defer":"warn","no-return-in-defer":"warn"}`, "its method-call check is not here: it only finds a deferred T.Method(v)"},
		{"defer", `arguments = [["call-chain", "loop"]]`, `{"no-defer-in-loop":"warn","no-deferred-call-chains":"warn"}`, ""},
		{"defer", `arguments = [["immediateRecover"]]`, `{"no-recover-outside-defer":"warn"}`, ""},
		{"defer", `arguments = [["recover", "return", "exit-after-defer", "methodCall"]]`, `{"no-exit-after-defer":"warn","no-recover-outside-defer":"warn","no-return-in-defer":"warn"}`, "its method-call check is not here"},
		{"defer", `arguments = [["method-call"]]`, "", "its method-call check is not here"},
		{"dot-imports", ``, `{"no-dot-imports":"warn"}`, ""},
		{"dot-imports", `arguments = [{ allowed-packages = ["github.com/onsi/gomega"] }]`, `{"no-dot-imports":{"severity":"warn","allow":["github.com/onsi/gomega"]}}`, ""},
		{"empty-block", ``, `{"no-empty-blocks":"warn"}`, "a block with a comment in it is fine here"},
		{"error-strings", ``, `{"use-error-string-format":"warn"}`, "here it also finds a capital letter at the start"},
		{"error-strings", `arguments = ["fail.New"]`, `{"use-error-string-format":{"severity":"warn","functions":["fail.New"]}}`, "here it also finds a capital letter at the start"},
		{"get-return", ``, `{"use-getter-return":"warn"}`, ""},
		{"import-alias-naming", ``, `{"use-import-alias-pattern":"warn"}`, ""},
		{"import-alias-naming", `arguments = ["^[a-z]+$"]`, `{"use-import-alias-pattern":{"severity":"warn","pattern":"^[a-z]+$"}}`, ""},
		{"import-alias-naming", `arguments = [{ allow-regex = "^x", deny-regex = "y" }]`, `{"use-import-alias-pattern":{"severity":"warn","pattern":"^x","deny":["y"]}}`, ""},
		{"import-alias-naming", `arguments = [{ denyRegex = "y" }]`, `{"use-import-alias-pattern":{"severity":"warn","pattern":".","deny":["y"]}}`, ""},
		{"imports-blocklist", `arguments = ["log", "net/**"]`, `{"no-restricted-imports":{"severity":"warn","packages":["log","net/..."]}}`, ""},
		{"imports-blacklist", `arguments = ["crypto/md5"]`, `{"no-restricted-imports":{"severity":"warn","packages":["crypto/md5"]}}`, ""},
		{"imports-blocklist", `arguments = ["log", "crypto/**/pkix"]`, `{"no-restricted-imports":{"severity":"warn","packages":["crypto/.../pkix","log"]}}`, ""},
		{"modifies-value-receiver", ``, `{"no-value-receiver-changes":"warn"}`, "a change that the method reads later is fine here"},
		{"identical-branches", ``, `{"no-identical-branches":"warn"}`, "here it also finds the cases of a switch that do the same"},
		{"identical-ifelseif-branches", ``, `{"no-identical-branches":"warn"}`, "here it also finds the cases of a switch that do the same"},
		{"identical-switch-branches", ``, `{"no-identical-branches":"warn"}`, ""},
		{"identical-switch-branches", `arguments = [{ allowIdenticalDefault = true }]`, `{"no-identical-branches":{"severity":"warn","allow":["default"]}}`, ""},
		{"identical-switch-branches", `arguments = [{ allow-identical-default = false }]`, `{"no-identical-branches":"warn"}`, ""},
		{"increment-decrement", ``, `{"use-inc-dec":"warn"}`, ""},
		{"redundant-import-alias", ``, `{"no-redundant-import-alias":"warn"}`, ""},
		{"receiver-naming", ``, `{"no-generic-receiver-names":"warn","use-consistent-receiver-names":"warn"}`, ""},
		{"receiver-naming", `arguments = [{ maxLength = 2 }]`, `{"max-receiver-name-length":{"severity":"warn","max":2},"no-generic-receiver-names":"warn","use-consistent-receiver-names":"warn"}`, ""},
		{"exported", ``, `{"no-repeated-package-name":"warn","use-doc-comment-format":"warn","use-exported-comments":"warn"}`, ""},
		{"exported", `arguments = ["sayRepetitiveInsteadOfStutters"]`, `{"no-repeated-package-name":"warn","use-doc-comment-format":"warn","use-exported-comments":"warn"}`, ""},
		{
			"exported", `arguments = ["checkPrivateReceivers", "check-public-interface", "disableStutteringCheck", "disableChecksOnConstants"]`,
			`{"use-doc-comment-format":{"severity":"warn","kinds":["types","functions","methods","variables","interface-methods","unexported-type-methods"]},` +
				`"use-exported-comments":{"severity":"warn","kinds":["types","functions","methods","variables","interface-methods","unexported-type-methods"]}}`, "",
		},
		{
			"exported", `arguments = ["disable-checks-on-types", "disableChecksOnFunctions", "disableChecksOnMethods", "disableChecksOnConstants", "disableChecksOnVariables"]`,
			`{"no-repeated-package-name":"warn"}`, "",
		},
		{
			"exported", `arguments = ["disableStutteringCheck", "disableChecksOnTypes", "disableChecksOnFunctions", "disableChecksOnMethods", "disableChecksOnConstants", "disableChecksOnVariables"]`,
			"", "",
		},
		{"struct-tag", ``, `{"no-invalid-struct-tags":"warn"}`, "what protobuf, required and validate tags say is not checked here"},
		{
			"struct-tag", `arguments = ["json, inline", "bson,outline,gnu", "!url", "!validate", "validate,color", "toml"]`,
			`{"no-invalid-struct-tags":{"severity":"warn","allow":["json:inline","bson:outline","bson:gnu","url"]}}`, "is not checked here",
		},
		{"time-date", ``, `{"no-invalid-dates":"warn","use-decimal-dates":"warn"}`, ""},
		{"unchecked-type-assertion", ``, `{"no-unchecked-type-assertions":"warn"}`, ""},
		{"unchecked-type-assertion", `arguments = [{ acceptIgnoredAssertionResult = true }]`, `{"no-unchecked-type-assertions":{"severity":"warn","allow":["_"]}}`, ""},
		{"unused-parameter", ``, `{"no-unused-params":"warn"}`, ""},
		{"unused-parameter", `arguments = [{ allow-regex = "^_" }]`, `{"no-unused-params":{"severity":"warn","allow":["^_"]}}`, ""},
		{"var-naming", ``, `{"use-go-naming":"warn","use-initialisms":"warn"}`, ""},
		{"var-naming", `arguments = [["ID"], ["GRPC"]]`, `{"use-go-naming":"warn","use-initialisms":{"severity":"warn","allow":["ID"],"words":["GRPC"]}}`, ""},
		{
			"var-naming", `arguments = [[], [], [{ upperCaseConst = true, skipPackageNameChecks = true }]]`,
			`{"use-go-naming":{"severity":"warn","allow":["^_?[A-Z][A-Z0-9]*(_[A-Z0-9]+)*$"]},"use-initialisms":"warn"}`,
			"only constants can be in upper case there, and any name here",
		},
		{"var-naming", `arguments = [["ID"], [], [{ skip-initialism-name-checks = true }]]`, `{"use-go-naming":"warn"}`, ""},
		{"superfluous-else", ``, `{"no-superfluous-else":"warn"}`, ""},
		{"indent-error-flow", `arguments = ["preserve-scope"]`, `{"no-superfluous-else":{"severity":"warn","keepScope":true}}`, ""},
		{"string-of-int", ``, "", "it needs the types of the code, which Serenity does not look at; go vet finds the same"},
		{"redundant-var-decl", ``, "", "it needs the types of the code, which Serenity does not look at"},
	} {
		t.Run(tt.name+" "+tt.args, func(t *testing.T) {
			content := "[rule." + tt.name + "]\n" + tt.args + "\n"
			if tt.want == "" {
				content += "[rule.get-return]\n" // a config must have some rule
			}

			r := migrated(t, content, Options{Path: "revive.toml"})

			if tt.want == "" {
				delete(r.Config.Linter.Rules, "use-getter-return")
			}

			if got := inline(t, r.Config.Linter.Rules); got != tt.want && (tt.want != "" || got != "{}") {
				t.Errorf("got %s", got)
			}

			if unmatched := slices.Contains(r.Unmatched, "revive "+tt.name) || slices.Contains(r.Unmatched, "revive imports-blocklist"); unmatched != (tt.want == "") {
				t.Errorf("unmatched: %v", r.Unmatched)
			}

			if got := inline(t, r.Differences); tt.note != "" && !strings.Contains(got, tt.note) || tt.note == "" && strings.Count(got, `"about"`) > 1 {
				t.Errorf("got the differences %s", got)
			}
		})
	}
}

// A rule for a problem that Go does not have any more is not one to keep Revive for.
func TestReviveRulesOfOldGo(t *testing.T) {
	r := migrated(t, "[rule.dot-imports]\n[rule.range-val-address]\n[rule.range-val-in-closure]\n", Options{Path: "revive.toml"})

	if len(r.Unmatched) > 0 || strings.Count(inline(t, r.Differences), "since Go 1.22 each turn of a loop has its own variables") != 2 {
		t.Errorf("got the unmatched %v and the differences %v", r.Unmatched, r.Differences)
	}
}

// Two rules there can be the same one here.
func TestReviveRulesTogether(t *testing.T) {
	for args, want := range map[string]string{
		``:                              `{"no-superfluous-else":"warn"}`,
		`arguments = ["preserveScope"]`: `{"no-superfluous-else":{"severity":"warn","keepScope":true}}`,
	} {
		r := migrated(t, "[rule.superfluous-else]\n"+args+"\n[rule.indent-error-flow]\narguments = [\"preserveScope\"]\n", Options{Path: "revive.toml"})

		if got := inline(t, r.Config.Linter.Rules); got != want {
			t.Errorf("%s: got %s", args, got)
		}
	}
}

// The option about the default of a switch counts when the rules about if are on too, and what they find
// more than there is only said when the one about switch is not.
func TestReviveIdenticalBranches(t *testing.T) {
	const cases = "[rule.identical-switch-branches]\n"

	for more, want := range map[string]struct {
		rules string
		notes int
	}{
		"": {`{"no-identical-branches":"warn"}`, 2},
		cases + "arguments = [{ allowIdenticalDefault = true }]\n": {`{"no-identical-branches":{"severity":"warn","allow":["default"]}}`, 0},
		cases + "disabled = true\n":                                {`{"no-identical-branches":"warn"}`, 2},
	} {
		r := migrated(t, "warningCode = 1\n[rule.identical-branches]\n[rule.identical-ifelseif-branches]\n"+more, Options{Path: "revive.toml"})

		if got := inline(t, r.Config.Linter.Rules); got != want.rules || len(r.Differences) != want.notes {
			t.Errorf("%s: got %s and the differences %v", more, got, r.Differences)
		}
	}
}

// Every rule of another linter that explain names is one that migrate knows.
func TestEveryEquivalentIsMigrated(t *testing.T) {
	const all = `version: "2"
linters:
  default: none
  enable: [cyclop, depguard, errname, forbidigo, forcetypeassert, funlen, gocognit, goconst, gocritic, gocyclo, goheader, gomodguard, gomodguard_v2, govet, lll, mnd, modernize, nakedret, nestif, perfsprint, prealloc, predeclared, revive, staticcheck, unparam, whitespace, wrapcheck]
  settings:
    depguard: { rules: { main: { deny: [{ pkg: log$, desc: use log/slog }] } } }
    gocritic: { enabled-checks: [builtinShadow, builtinShadowDecl, deferInLoop, dupImport, importShadow, nestingReduce, paramTypeCombine, tooManyResultsChecker, unnamedResult] }
    goheader: { template: Copyright }
    gomodguard: { blocked: { modules: [{ github.com/pkg/errors: { recommendations: [errors] } }] } }
    gomodguard_v2: { blocked: [{ module: github.com/a/b, reason: old }] }
    revive:
      enable-all-rules: true
      rules:
        - { name: comments-density, arguments: [5] }
        - { name: file-header, arguments: [Copyright] }
        - { name: file-length-limit, arguments: [{ max: 9 }] }
        - { name: imports-blocklist, arguments: [fmt] }
        - { name: receiver-naming, arguments: [{ max-length: 1 }] }
        - { name: banned-characters, arguments: [é] }
        - { name: enforce-map-style, arguments: [make] }
        - { name: enforce-slice-style, arguments: [nil] }
        - { name: enforce-repeated-arg-type-style, arguments: [short] }
        - { name: string-format, arguments: [[panic, /^a/]] }
    staticcheck: { checks: [all] }
`

	r := migrated(t, all, Options{Path: ".golangci.yml", Similar: true})

	got := map[string]bool{}
	for _, match := range r.Rules {
		got[match.From+": "+match.Rule] = true
	}

	want := map[string]bool{}

	for _, name := range rules.LintRules() {
		for _, from := range slices.Concat(rules.RuleNamed(name).Same, rules.RuleNamed(name).Similar) {
			want[from+": "+name] = true
		}
	}

	if !maps.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
	}

	if want := []string{
		"gocritic", "govet", "modernize", "revive inefficient-map-lookup", "revive redundant-var-decl", "revive string-of-int",
		"revive time-equal", "revive unclosed-http-body", "revive unhandled-error", "staticcheck",
	}; !slices.Equal(r.Unmatched, want) {
		t.Errorf("unmatched: %v", r.Unmatched)
	}
}

func TestFindsTheConfig(t *testing.T) {
	const (
		reviveTOML = "[rule.dot-imports]\n"
		golangciV2 = "version: \"2\"\nlinters: { default: none, enable: [nakedret] }\n"
	)

	for name, tt := range map[string]struct {
		files map[string]string
		opts  Options
		want  string // the linter, the config, and the output
		err   string
		hint  string
	}{
		"revive":        {map[string]string{"revive.toml": reviveTOML}, Options{}, "revive revive.toml serenity.json", "", ""},
		"hidden":        {map[string]string{".revive.toml": reviveTOML}, Options{}, "revive .revive.toml serenity.json", "", ""},
		"golangci":      {map[string]string{".golangci.yaml": golangciV2}, Options{}, "golangci-lint .golangci.yaml serenity.json", "", ""},
		"golangci TOML": {map[string]string{".golangci.toml": "version = \"2\"\n[linters]\nenable = [\"nakedret\"]\n"}, Options{}, "golangci-lint .golangci.toml serenity.json", "", ""},
		"golangci JSON": {map[string]string{".golangci.json": `{"version": "2", "linters": {"enable": ["nakedret"]}}`}, Options{}, "golangci-lint .golangci.json serenity.json", "", ""},
		"above":         {map[string]string{"../../.golangci.yml": golangciV2, "../../.git/HEAD": ""}, Options{}, "golangci-lint ../../.golangci.yml ../../serenity.json", "", ""},
		"other repo":    {map[string]string{"../../.golangci.yml": golangciV2, "../.git/HEAD": ""}, Options{}, "", "found no config of Revive or golangci-lint", "name a file with --path"},
		"both":          {map[string]string{"revive.toml": reviveTOML, ".golangci.yml": golangciV2}, Options{}, "", "found more than one config: revive.toml, .golangci.yml", "say which one: serenity migrate --path revive.toml"},
		"named":         {map[string]string{"revive.toml": reviveTOML, ".golangci.yml": golangciV2}, Options{Linter: "golangci"}, "golangci-lint .golangci.yml serenity.json", "", ""},
		"path":          {map[string]string{"revive.toml": reviveTOML, "ci/lint.yml": golangciV2}, Options{Path: "ci/lint.yml"}, "golangci-lint ci/lint.yml serenity.json", "", ""},
		"path revive":   {map[string]string{"ci/lint.toml": reviveTOML}, Options{Path: "ci/lint.toml"}, "revive ci/lint.toml serenity.json", "", ""},
		"path unclear":  {map[string]string{"ci/lint.toml": "severity = \"error\"\n"}, Options{Path: "ci/lint.toml"}, "", "cannot tell which linter ci/lint.toml is for", "say it: serenity migrate revive --path ci/lint.toml, or golangci"},
		"no path":       {nil, Options{Path: "revive.toml"}, "", `could not read "revive.toml"`, ""},
		"output":        {map[string]string{"revive.toml": reviveTOML}, Options{Output: "lint.jsonc"}, "revive revive.toml lint.jsonc", "", ""},
		"no config":     {nil, Options{Linter: "Revive"}, "revive  serenity.json", "", ""},
		"nothing":       {nil, Options{}, "", "found no config of Revive or golangci-lint", "name a file with --path"},
		"other linter":  {nil, Options{Linter: "eslint"}, "", `no migration from "eslint"`, "use revive or golangci"},
		"misspelled":    {nil, Options{Linter: "golangcy"}, "", `no migration from "golangcy"`, "did you mean golangci?"},
		"bad preset":    {nil, Options{Linter: "revive", Preset: "stict"}, "", `unknown preset "stict"`, "did you mean strict?"},
		"bad TOML":      {map[string]string{"revive.toml": "[rule.dot-imports]\nx = \n"}, Options{}, "", "revive.toml:2:", ""},
		"bad YAML":      {map[string]string{".golangci.yml": "version: \"2\"\nlinters: [\n"}, Options{}, "", ".golangci.yml:", ""},
		"no rule":       {map[string]string{"revive.toml": "[rule.unhandled-error]\n"}, Options{}, "", "no rule here does what revive.toml has on", "serenity init creates a config"},
		"only similar":  {map[string]string{".golangci.yml": "version: \"2\"\nlinters: { default: none, enable: [wrapcheck] }\n"}, Options{}, "", "no rule here does what .golangci.yml has on", "add --similar to turn on no-unwrapped-errors, which is close to wrapcheck"},
		"there":         {map[string]string{"revive.toml": reviveTOML, "serenity.json": "{}"}, Options{}, "", "serenity.json already exists", "add --force to overwrite it"},
		"force":         {map[string]string{"revive.toml": reviveTOML, "serenity.json": "{}"}, Options{Force: true}, "revive revive.toml serenity.json", "", ""},
		"other there":   {map[string]string{"revive.toml": reviveTOML, "serenity.jsonc": "{}"}, Options{Force: true}, "", "there is already a config, serenity.jsonc", "delete it first"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			t.Chdir(root)

			if err := os.MkdirAll("a/b", 0o755); err != nil {
				t.Fatal(err)
			}

			t.Chdir("a/b")

			for path, content := range tt.files {
				path = filepath.FromSlash(path)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}

				if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			var out strings.Builder

			tt.opts.Format = "json"
			if tt.opts.Preset == "" {
				tt.opts.Preset = "none"
			}

			err := Run(&out, nil, tt.opts)

			if tt.err != "" {
				if exception.ExitCode(err) != exception.ExitUsage || !strings.Contains(filepath.ToSlash(err.Error()), tt.err) || !strings.HasPrefix(filepath.ToSlash(exception.Hint(err)), tt.hint) {
					t.Errorf("got the error %v (hint %q)", err, exception.Hint(err))
				}

				if data, _ := os.ReadFile("serenity.json"); string(data) != tt.files["serenity.json"] {
					t.Errorf("serenity.json is now %s", data)
				}

				return
			}

			if err != nil {
				t.Fatalf("%v (hint %q)", err, exception.Hint(err))
			}

			r := answer{}
			if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
				t.Fatal(err)
			}

			if got := r.Linter + " " + r.From + " " + r.Output; filepath.ToSlash(got) != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}

			if _, err := config.Read(r.Output); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestGolangciRules(t *testing.T) {
	const tests = `"no-bool-literal-compare":"off"`

	for name, tt := range map[string]struct {
		linters   string // the block of version 2, but its default
		rules     string
		overrides string
		notes     []string
	}{
		"lll": {
			`enable: [lll]`, `{"max-line-length":{"severity":"error","max":120}}`, ``, nil,
		},
		"lll, tabs": {
			`enable: [lll]
  settings: { lll: { line-length: 140, tab-width: 4 } }`,
			`{"max-line-length":{"severity":"error","max":140,"tabWidth":4}}`, ``, nil,
		},
		"nakedret": {
			`enable: [nakedret]`, `{"no-bare-returns":{"severity":"error","max":31}}`, ``, nil,
		},
		"nakedret, none": {
			`enable: [nakedret]
  settings: { nakedret: { max-func-lines: 0 } }`,
			`{"no-bare-returns":"error"}`, ``, nil,
		},
		"mnd": {
			`enable: [mnd]
  settings: { mnd: { ignored-numbers: ["0644", 10, "2"], ignored-files: ["enc.*\\.go,/gen/"], ignored-functions: ["^math\\.,p?flag\\.", "^os\\."] } }`,
			`{"no-magic-numbers":{"severity":"error","allow":[2,10,420],"allowIn":["^math\\.","p?flag\\.","^os\\."]}}`,
			`{"files":["*_test.go","enc*.go","gen/"],"rules":{"no-magic-numbers":"off"}}`,
			[]string{"it only looks at numbers in some places, and this rule anywhere"},
		},
		"staticcheck": {
			`enable: [staticcheck]`,
			`{"no-basic-context-keys":"error","no-blank-range-value":"error","no-bool-literal-compare":"error","no-dot-imports":"error","no-duplicate-imports":"error","no-duration-unit-suffix":"error","no-generic-receiver-names":"error","no-identical-conditions":"error","no-identical-operands":"error","no-invalid-struct-tags":"error","no-param-reassign":"error","no-redundant-bool-if":"error","no-redundant-var-declarations":"error","no-unconditional-recursion":"error","no-useless-break":"error","no-useless-return":"error","no-value-receiver-changes":"error","use-error-last":"error","use-error-naming":"error","use-error-string-format":"error","use-errorf":"error"}`,
			`{"files":["*_test.go"],"rules":{"no-bool-literal-compare":"off","no-dot-imports":"off"}}`, nil,
		},
		"staticcheck, checks": {
			`enable: [staticcheck, lll]
  settings: { staticcheck: { checks: [all, "-ST*", "ST1005", "-S1002"] } }`,
			`{"max-line-length":{"severity":"error","max":120},"no-basic-context-keys":"error","no-blank-range-value":"error","no-identical-conditions":"error","no-identical-operands":"error","no-invalid-struct-tags":"error","no-param-reassign":"error","no-redundant-bool-if":"error","no-redundant-var-declarations":"error","no-unconditional-recursion":"error","no-useless-break":"error","no-useless-return":"error","no-value-receiver-changes":"error","use-error-string-format":"error","use-errorf":"error"}`, ``, nil,
		},
		"staticcheck, only negatives": {
			`enable: [staticcheck, lll]
  settings: { staticcheck: { checks: ["-SA1019"] } }`,
			`{"max-line-length":{"severity":"error","max":120}}`, ``, nil,
		},
		"staticcheck, a category": {
			`enable: [staticcheck]
  settings: { staticcheck: { checks: ["S*"] } }`,
			`{"no-blank-range-value":"error","no-bool-literal-compare":"error","no-redundant-bool-if":"error",` +
				`"no-useless-break":"error","no-useless-return":"error","use-errorf":"error"}`, `{"files":["*_test.go"],"rules":{` + tests + `}}`, nil,
		},
		"staticcheck, a prefix": {
			`enable: [staticcheck]
  settings: { staticcheck: { checks: ["ST1*", "-ST1001"], dot-import-whitelist: [fmt] } }`,
			`{"no-duplicate-imports":"error","no-duration-unit-suffix":"error","no-generic-receiver-names":"error","no-redundant-var-declarations":"error","use-consistent-receiver-names":"error","use-doc-comment-format":"error",` +
				`"use-error-last":"error","use-error-naming":"error","use-error-string-format":"error","use-go-naming":"error",` +
				`"use-initialisms":{"severity":"error","allow":["IDS","LHS","RHS"],"words":["GID","SIP","RTP","AMQP","DB","TS"]},"use-package-comments":"error","use-package-name-format":"error"}`, ``, nil,
		},
		"staticcheck, its own initialisms": {
			`enable: [staticcheck]
  settings: { staticcheck: { checks: [ST1003, ST1020], initialisms: [ID, GRPC, ACL, API, ASCII, CPU, CSS, DNS, EOF, GUID, HTML, HTTP, HTTPS, IDS, JSON, LHS, QPS, RAM, RHS, RPC, SLA, SMTP, SQL, SSH, TCP, TLS, TTL, UDP, UI, UID, UUID, URI, UTF8, VM, XML, XMPP, XSRF, XSS] } }`,
			`{"use-doc-comment-format":{"severity":"error","kinds":["functions","methods"]},"use-go-naming":"error","use-initialisms":{"severity":"error","allow":["IP","URL"],"words":["GRPC"]},"use-package-name-format":"error"}`, ``, nil,
		},
		"stylecheck is staticcheck": {
			`enable: [stylecheck]
  settings: { staticcheck: { checks: ["ST1001"], dot-import-whitelist: [fmt] } }`,
			`{"no-dot-imports":{"severity":"error","allow":["fmt"]}}`, `{"files":["*_test.go"],"rules":{"no-dot-imports":"off"}}`, nil,
		},
		"gocritic": {
			`enable: [gocritic]`,
			`{"no-exit-after-defer":"error","no-identical-branches":"error","no-identical-conditions":"error","no-identical-operands":"error","no-single-case-switch":"error","use-comment-spacing":"error","use-lowercase-locals":"error"}`, ``, []string{"it looks at variables too here", codeIsFine},
		},
		"gocritic, a tag": {
			`enable: [gocritic]
  settings: { gocritic: { enabled-tags: [experimental], disabled-checks: [dupCase, dupSubExpr] } }`,
			`{"max-results":{"severity":"error","max":5},"no-builtin-shadowing":"error","no-defer-in-loop":"error","no-duplicate-imports":"error","no-exit-after-defer":"error","no-identical-branches":"error","no-single-case-switch":"error","use-comment-spacing":"error","use-lowercase-locals":"error"}`, ``, []string{"it looks at variables too here", codeIsFine},
		},
		"gocritic, only some": {
			`enable: [gocritic]
  settings: { gocritic: { disable-all: true, enabled-checks: [dupCase, builtinShadow] } }`,
			`{"no-builtin-shadowing":"error","no-identical-conditions":"error"}`, ``, nil,
		},
		"gocritic, a tag off": {
			`enable: [gocritic, lll]
  settings: { gocritic: { disabled-tags: [diagnostic] } }`,
			`{"max-line-length":{"severity":"error","max":120},"no-single-case-switch":"error","use-comment-spacing":"error","use-lowercase-locals":"error"}`, ``, []string{"it looks at variables too here", codeIsFine},
		},
		"govet": {
			`enable: [govet]`, `{"no-atomic-assign":"error","no-invalid-struct-tags":"error","no-sync-by-value":"error","no-unreachable-code":"error"}`, ``, nil,
		},
		"govet, disabled": {
			`enable: [govet, lll]
  settings: { govet: { disable: [unreachable] } }`,
			`{"max-line-length":{"severity":"error","max":120},"no-atomic-assign":"error","no-invalid-struct-tags":"error","no-sync-by-value":"error"}`, ``, nil,
		},
		"govet, only some": {
			`enable: [govet, lll]
  settings: { govet: { disable-all: true, enable: [printf] } }`,
			`{"max-line-length":{"severity":"error","max":120}}`, ``, nil,
		},
		"govet, by its name": {
			`enable: [govet]
  settings: { govet: { disable-all: true, enable: [unreachable] } }`,
			`{"no-unreachable-code":"error"}`, ``, nil,
		},
		"predeclared and errname": {
			`enable: [predeclared, errname]
  settings: { predeclared: { ignore: ["max, min", any], qualified-name: true } }`,
			`{"no-builtin-shadowing":{"severity":"error","allow":["max","min","any"]},"use-error-naming":"error"}`, ``,
			[]string{"it also looks at the names of error types", "it also looks at methods and fields"},
		},
		"comments left out": {
			`enable: [revive, staticcheck]
  settings: { revive: { rules: [{ name: exported }, { name: package-comments }] }, staticcheck: { checks: [ST1000, ST1006, ST1021] } }
  exclusions: { presets: [comments, legacy] }`,
			`{"no-generic-receiver-names":"error","no-repeated-package-name":"error"}`, ``, nil,
		},
		"gomodguard": {
			`enable: [gomodguard]
  settings: { gomodguard: { blocked: { modules: [{ github.com/pkg/errors: { recommendations: [errors, github.com/a/b], reason: archived } }], versions: [{ github.com/x/y: { version: "< 1" } }], local-replace-directives: true }, allowed: { domains: [golang.org] } } }`,
			`{"no-restricted-imports":{"severity":"error","packages":{"github.com/pkg/errors/...":"use errors or github.com/a/b: archived"}}}`, ``,
			[]string{"its versions have no equivalent", localReplaces, "what it allows was left out, as no go.mod says which packages are your own"},
		},
		"gomodguard_v2": {
			`enable: [gomodguard_v2]
  settings: { gomodguard_v2: { blocked: [{ module: github.com/a/b, reason: old }, { module: "x/.*", match-type: regex }, { module: github.com/c/d, version: "< 2" }], local-replace-directives: true } }`,
			`{"no-restricted-imports":{"severity":"error","packages":{"github.com/a/b/...":"old"}}}`, ``,
			[]string{"x/.* cannot be blocked here", "github.com/c/d cannot be blocked by its version here", localReplaces},
		},
		"depguard": {
			`enable: [depguard]
  settings: { depguard: { rules: { main: { deny: [{ pkg: "log$", desc: "use log/slog" }, { pkg: github.com/pkg/errors/, desc: "a\n b" }, { pkg: $gostd }], allow: [fmt] } } } }`,
			`{"no-restricted-imports":{"severity":"error","packages":{"...":"","github.com/pkg/errors/...":"a b","log":"use log/slog","std":""}}}`, ``, nil,
		},
		"depguard, lists": {
			`enable: [depguard]
  settings:
    depguard:
      rules:
        main: { files: [$all, "!$test"], deny: [{ pkg: "log$" }] }
        api: { files: ["**/api/**"], deny: [{ pkg: "os$" }] }
        tests: { files: [$test], deny: [{ pkg: "io$" }] }`,
			`{"no-restricted-imports":{"severity":"error","packages":["log"]}}`,
			`{"files":["api/"],"rules":{"no-restricted-imports":{"severity":"error","packages":["log","os"]}}}` +
				`{"files":["*_test.go"],"rules":{"no-restricted-imports":{"severity":"error","packages":["io"]}}}` +
				`{"files":["**/api/**/*_test.go"],"rules":{"no-restricted-imports":{"severity":"error","packages":["io","os"]}}}`, nil,
		},
		"two linters for one rule": {
			`enable: [lll, funlen, revive]
  settings:
    lll: { line-length: 100 }
    funlen: { lines: 40, statements: 0, ignore-comments: false }
    revive: { severity: warning, rules: [{ name: line-length-limit, arguments: [90], exclude: [TEST] }, { name: function-length, arguments: [0, 60] }] }`,
			`{"max-func-lines":{"severity":"error","max":42},"max-func-statements":{"severity":"error","max":40},"max-line-length":{"severity":"error","max":90,"tabWidth":4}}`,
			`{"files":["*_test.go"],"rules":{"max-line-length":{"severity":"error","max":100}}}`,
			[]string{"the statements of every function literal count here"},
		},
		"revive without settings": {
			`enable: [revive]`,
			`{"no-basic-context-keys":"error","no-blank-imports":"error","no-blank-range-value":"error","no-builtin-shadowing":"error","no-dot-imports":"error","no-duration-unit-suffix":"error","no-empty-blocks":"error","no-generic-receiver-names":"error","no-redundant-var-declarations":"error","no-repeated-package-name":"error","no-superfluous-else":"error","no-unexported-returns":"error","no-unreachable-code":"error","no-unused-params":"error","use-consistent-receiver-names":"error","use-context-first":"error","use-doc-comment-format":"error","use-error-last":"error","use-error-naming":"error","use-error-string-format":"error","use-errorf":"error","use-exported-comments":"error","use-go-naming":"error","use-inc-dec":"error","use-initialisms":"error","use-package-comments":"error"}`, ``,
			[]string{"a block with a comment in it is fine here", "here it also finds a capital letter at the start"},
		},
		"revive with only a severity": {
			`enable: [revive, lll]
  settings: { revive: { severity: warning } }`,
			`{"max-line-length":{"severity":"error","max":120}}`, ``, nil,
		},
		"revive, with a blocklist by file": {
			`enable: [revive]
  settings: { revive: { rules: [{ name: imports-blocklist, arguments: [log, { packages: [os], paths: ["**/api/**"] }], exclude: ["**/*_test.go"] }] } }`,
			`{"no-restricted-imports":{"severity":"error","packages":["log"]}}`,
			`{"files":["api/"],"rules":{"no-restricted-imports":{"severity":"error","packages":["log","os"]}}}` +
				`{"files":["*_test.go"],"rules":{"no-restricted-imports":"off"}}`, nil,
		},
		"exclusions": {
			`enable: [lll, revive]
  settings: { revive: { rules: [{ name: empty-block }, { name: dot-imports }, { name: defer, arguments: [[loop]] }] } }
  exclusions:
    rules:
      - { path: _test\.go, linters: [lll] }
      - { path: ^(api|gen)/, linters: [lll, revive] }
      - { path: nothing/, linters: [revive] }
      - { text: "empty-block: this block is empty, you can remove it", linters: [revive] }
      - { text: "^defer:", path: api/, linters: [revive] }
      - { source: "^//go:generate", linters: [lll] }
      - { text: "dot-imports: should not use dot imports", linters: [revive] }`,
			`{"max-line-length":{"severity":"error","max":120,"allow":["^//go:generate"]},"no-defer-in-loop":"error","no-dot-imports":"error"}`,
			`{"files":["*_test.go"],"rules":{"max-line-length":"off"}}` +
				`{"files":["/api/","/gen/"],"rules":{"max-line-length":"off","no-defer-in-loop":"off","no-dot-imports":"off"}}` +
				`{"files":["api/"],"rules":{"no-defer-in-loop":"off"}}`,
			[]string{
				"its exclusion by text has no equivalent: dot-imports: should not use dot imports",
				"these match no file, left out: nothing/",
			},
		},
		"exclusions by code": {
			`enable: [staticcheck, revive]
  settings: { revive: { rules: [{ name: empty-block }, { name: defer, arguments: [[loop]] }] }, staticcheck: { checks: [ST1005] } }
  exclusions:
    rules:
      - { source: "// Deprecated:", linters: [staticcheck, revive] }
      - { path-except: _test\.go, linters: [revive] }
      - { text: "S1002", source: x, linters: [staticcheck] }`,
			`{"no-defer-in-loop":"error","no-empty-blocks":"error","use-error-string-format":"error"}`, ``,
			[]string{
				"a block with a comment in it is fine here",
				"its exclusion by source has no equivalent: // Deprecated:",
				"its exclusion by source has no equivalent: // Deprecated:",
				"its exclusion by path-except has no equivalent: _test\\.go",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := migrated(t, "version: \"2\"\nlinters:\n  default: none\n  "+tt.linters+"\n", Options{Path: ".golangci.yml"},
				"a.go", "a_test.go", "enc.go", "api/a.go", "api/a_test.go", "gen/a.go", "x/api/b.go")

			if got := inline(t, r.Config.Linter.Rules); got != tt.rules {
				t.Errorf("got the rules %s", got)
			}

			overrides := ""
			for _, over := range r.Config.Linter.Overrides {
				overrides += string(over)
			}

			if overrides != tt.overrides {
				t.Errorf("got the overrides %s", overrides)
			}

			var notes []string
			for _, note := range r.Differences {
				notes = append(notes, note.Text)
			}

			if !slices.Equal(notes, tt.notes) {
				t.Errorf("got the differences %q", notes)
			}
		})
	}
}

// What a config of golangci-lint has besides the linters and their settings.
func TestGolangciConfig(t *testing.T) {
	for name, tt := range map[string]struct {
		content string
		preset  string
		want    string // the config but its schema
	}{
		"standard": {
			"version: \"2\"\n", "",
			`{"preset":"none","rules":{"no-atomic-assign":"error","no-basic-context-keys":"error","no-blank-range-value":"error","no-bool-literal-compare":"error","no-dot-imports":"error","no-duplicate-imports":"error","no-duration-unit-suffix":"error","no-generic-receiver-names":"error","no-identical-conditions":"error","no-identical-operands":"error","no-invalid-struct-tags":"error","no-param-reassign":"error","no-redundant-bool-if":"error","no-redundant-var-declarations":"error","no-sync-by-value":"error","no-unconditional-recursion":"error","no-unreachable-code":"error","no-useless-break":"error","no-useless-return":"error","no-value-receiver-changes":"error","use-error-last":"error","use-error-naming":"error","use-error-string-format":"error","use-errorf":"error"},"overrides":[{"files":["*_test.go"],"rules":{"no-bool-literal-compare":"off","no-dot-imports":"off"}}]}`,
		},
		"a number as the version": {
			"version: 2\nlinters: { default: none, enable: [nakedret] }\n", "",
			`{"preset":"none","rules":{"no-bare-returns":{"severity":"error","max":31}}}`,
		},
		"disabled": {
			"version: \"2\"\nlinters: { enable: [nakedret, lll], disable: [govet, staticcheck, lll] }\n", "",
			`{"preset":"none","rules":{"no-bare-returns":{"severity":"error","max":31}}}`,
		},
		"disabled, with a preset": {
			"version: \"2\"\nlinters: { default: none, enable: [nakedret, revive], disable: [prealloc, lll], settings: { revive: { rules: [{ name: argument-limit, disabled: true }] } } }\n", "recommended",
			`{"preset":"recommended","rules":{"max-params":"off","no-bare-returns":{"severity":"error","max":31},"use-slice-capacity":"off"}}`,
		},
		"fast": {
			"version: \"2\"\nlinters: { default: fast, disable: [mnd, funlen, lll, depguard] }\n", "",
			`{"preset":"none","rules":{"max-cognitive-complexity":{"severity":"error","max":30},"max-cyclomatic-complexity":{"severity":"error","max":10},"no-bare-returns":{"severity":"error","max":31},"no-padded-blocks":"error"}}`,
		},
		"no tests": {
			"version: \"2\"\nrun: { tests: false }\nlinters: { default: none, enable: [mnd] }\n", "",
			`{"preset":"none","rules":{"no-magic-numbers":"error"}} {"exclude":["*_test.go"]}`,
		},
		"files": {
			"version: \"2\"\nlinters: { default: none, enable: [nakedret], exclusions: { generated: disable, paths: [(^|/)mocks/, \"\\\\.pb\\\\.go$\", third_party$] } }\n", "",
			`{"preset":"none","rules":{"no-bare-returns":{"severity":"error","max":31}}} {"exclude":["mocks/","*.pb.go"],"generated":"lint"}`,
		},
		"severity": {
			"version: \"2\"\nlinters: { default: none, enable: [nakedret, lll, mnd] }\nseverity: { default: \"@linter\", rules: [{ linters: [lll], severity: info }, { linters: [mnd], severity: warning }] }\n", "",
			`{"preset":"none","rules":{"max-line-length":{"severity":"info","max":120},"no-bare-returns":{"severity":"error","max":31},"no-magic-numbers":"warn"},"overrides":[{"files":["*_test.go"],"rules":{"no-magic-numbers":"off"}}]} {"failOn":"info"}`,
		},
		"no limits": {
			"version: \"2\"\nissues: { max-issues-per-linter: 0, max-same-issues: 0 }\nlinters: { default: none, enable: [nakedret] }\n", "",
			`{"preset":"none","rules":{"no-bare-returns":{"severity":"error","max":31}}} {"max":0}`,
		},
		"version 1": {
			"linters: { enable: [gomnd, stylecheck] }\nlinters-settings: { gomnd: { ignored-numbers: [\"5\"] }, stylecheck: { checks: [ST1005] } }\n", "",
			`{"preset":"none","rules":{"no-atomic-assign":"error","no-basic-context-keys":"error","no-blank-range-value":"error","no-bool-literal-compare":"error","no-identical-conditions":"error","no-identical-operands":"error","no-invalid-struct-tags":"error","no-magic-numbers":{"severity":"error","allow":[5]},"no-param-reassign":"error","no-redundant-bool-if":"error","no-sync-by-value":"error","no-unconditional-recursion":"error","no-unreachable-code":"error","no-useless-break":"error","no-useless-return":"error","no-value-receiver-changes":"error","use-error-string-format":"error","use-errorf":"error"},"overrides":[{"files":["*_test.go"],"rules":{"no-bool-literal-compare":"off","no-magic-numbers":"off"}}]} {"exclude":["third_party/"]}`,
		},
		"version 1, its exclusions": {
			"run: { skip-files: [\"x\\\\.go\"] }\nlinters: { disable-all: true, enable: [lll, nakedret] }\nissues: { exclude-dirs-use-default: false, exclude-dirs: [mocks], exclude-files: [\".*\\\\.pb\\\\.go$\"], exclude-rules: [{ path: _test\\.go, linters: [lll] }], exclude-generated: disable }\nseverity: { default-severity: warning }\n", "",
			`{"preset":"none","rules":{"max-line-length":{"severity":"warn","max":120},"no-bare-returns":{"severity":"warn","max":31}},"overrides":[{"files":["*_test.go"],"rules":{"max-line-length":"off"}}]} {"exclude":["x.go","*.pb.go","mocks/"],"generated":"lint"}`,
		},
		"version 1, a text": {
			"linters: { disable-all: true, enable: [stylecheck, revive] }\nissues: { exclude: [\"^ST1005: \", \"exported\", \"defer: x\"] }\nlinters-settings: { revive: { rules: [{ name: defer, arguments: [[loop]] }] }, stylecheck: { checks: [ST1001, ST1005] } }\nrun: { skip-dirs-use-default: false }\n", "",
			`{"preset":"none","rules":{"no-defer-in-loop":"error","no-dot-imports":"error"},"overrides":[{"files":["*_test.go"],"rules":{"no-dot-imports":"off"}}]}`,
		},
		"version 1, all": {
			"linters: { enable-all: true, fast: true, disable: [gomnd, lll, funlen, depguard] }\nlinters-settings: { predeclared: { ignore: \"new, len\", q: true } }\nrun: { skip-dirs-use-default: false }\n", "",
			`{"preset":"none","rules":{"max-cognitive-complexity":{"severity":"error","max":30},"max-cyclomatic-complexity":{"severity":"error","max":10},"no-bare-returns":{"severity":"error","max":31},"no-builtin-shadowing":{"severity":"error","allow":["new","len"]},"no-padded-blocks":"error"}}`,
		},
		"version 1, funlen": { // its last release leaves comments out unless told not to
			"linters: { disable-all: true, enable: [funlen] }\nrun: { skip-dirs-use-default: false }\n", "",
			`{"preset":"none","rules":{"max-func-lines":{"severity":"error","max":62,"skip":["comments"]},"max-func-statements":{"severity":"error","max":40}}}`,
		},
		"version 1, comments": {
			"linters: { disable-all: true, enable: [revive, stylecheck] }\nlinters-settings: { revive: { rules: [{ name: exported }, { name: package-comments }] }, stylecheck: { checks: [ST1000, ST1016, ST1020] } }\nrun: { skip-dirs-use-default: false }\n", "all",
			`{"preset":"all","rules":{"no-repeated-package-name":"error","use-consistent-receiver-names":"error","use-doc-comment-format":"off","use-exported-comments":"off","use-package-comments":"off"}}`,
		},
		"version 1, some comments": {
			"linters: { disable-all: true, enable: [revive] }\nlinters-settings: { revive: { rules: [{ name: exported }, { name: package-comments }] } }\nissues: { include: [EXC0012, EXC0015] }\nrun: { skip-dirs-use-default: false }\n", "",
			`{"preset":"none","rules":{"no-repeated-package-name":"error","use-exported-comments":"error","use-package-comments":"error"}}`,
		},
		"version 1, all comments": {
			"linters: { disable-all: true, enable: [stylecheck] }\nlinters-settings: { stylecheck: { checks: [ST1000, ST1020] } }\nissues: { exclude-use-default: false }\nrun: { skip-dirs-use-default: false }\n", "",
			`{"preset":"none","rules":{"use-doc-comment-format":{"severity":"error","kinds":["functions","methods"]},"use-package-comments":"error"}}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := migrated(t, tt.content, Options{Path: ".golangci.yml", Preset: tt.preset},
				"a.go", "a_test.go", "x.go", "x.pb.go", "pkg/mocks/m.go", "third_party/t/t.go")

			got := inline(t, r.Config.Linter)
			for _, part := range []json.RawMessage{r.Config.Files, r.Config.Issues} {
				if part != nil {
					got += " " + string(part)
				}
			}

			got = strings.NewReplacer(`"Preset"`, `"preset"`, `"Rules"`, `"rules"`, `,"Overrides":null`, "", `"Overrides"`, `"overrides"`).Replace(got)
			if got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestReviveConfig(t *testing.T) {
	r := migrated(t, `ignoreGeneratedHeader = true
severity = "error"
confidence = 0.3
errorCode = 1
enable-default-rules = true
exclude = ["./gen/...", "a.go"]
[rule.empty-block]
severity = "warning"
exclude = ["TEST", "~^x", "**/*.pb.go"]
[rule.dot-imports]
disabled = true
[rule.error-strings]
disabled = true
[rule.range]
disabled = true
`, Options{Path: "revive.toml", Preset: "recommended"}, "a.go", "b.pb.go", "gen/a.go", "x.go", "y/x.go", "y/y_test.go")

	if got, want := inline(t, r.Config.Linter.Rules), `{"no-basic-context-keys":"error","no-blank-imports":"error","no-builtin-shadowing":"error","no-dot-imports":"off","no-duration-unit-suffix":"error","no-empty-blocks":"warn","no-generic-receiver-names":"error","no-redundant-var-declarations":"error","no-repeated-package-name":"error","no-superfluous-else":"error","no-unexported-returns":"error","no-unreachable-code":"error","no-unused-params":"error","use-consistent-receiver-names":"error","use-context-first":"error","use-doc-comment-format":"error","use-error-last":"error","use-error-naming":"error","use-errorf":"error","use-exported-comments":"error","use-go-naming":"error","use-inc-dec":"error","use-initialisms":"error","use-package-comments":"error"}`; got != want {
		t.Errorf("got the rules %s", got)
	}

	if got, want := inline(t, r.Config.Linter.Overrides), `[{"files":["*_test.go","/x*","*.pb.go"],"rules":{"no-empty-blocks":"off"}}]`; got != want {
		t.Errorf("got the overrides %s", got)
	}

	if got, want := string(r.Config.Files)+string(r.Config.Issues), `{"exclude":["/gen/","/a.go"],"generated":"lint"}{"failOn":"error"}`; got != want {
		t.Errorf("got the files and the issues %s", got)
	}

	if len(r.Unmatched) > 0 || len(r.Differences) != 1 || r.Differences[0].About != "revive empty-block" {
		t.Errorf("got the unmatched %v and the differences %v", r.Unmatched, r.Differences)
	}
}

func TestReport(t *testing.T) {
	const (
		all = `version: "2"
linters:
  enable: [bodyclose, depguard, nakedret, revive, wrapcheck]
  settings:
    depguard: { rules: { main: { deny: [{ pkg: log, desc: use log/slog }, { pkg: os }] } } }
    revive: { rules: [{ name: argument-limit, arguments: [4] }, { name: exported, arguments: [checkPublicInterface] }, { name: string-of-int }] }
    staticcheck: { checks: [S1002, ST1001, ST1005] }
  exclusions:
    paths: [mocks/, examples$]
    rules: [{ path: _test\.go, linters: [depguard] }]
`
		one  = "[rule.dot-imports]\n[rule.empty-block]\n"
		many = "version: \"2\"\nlinters: { default: none, enable: [a, b, c, d, e, f, g, h, i, j, k, l, m, n, nakedret] }\n"
	)

	for name, tt := range map[string]struct {
		file, content string
		opts          Options
		want          string
	}{
		"everything": {".golangci.yml", all, Options{Again: "serenity migrate"}, `done  created serenity.json from .golangci.yml, with 13 rules

  nakedret               no-bare-returns • max 31
  depguard               no-restricted-imports • 2 packages • not in *_test.go
  staticcheck S1002      no-bool-literal-compare • not in *_test.go
  staticcheck ST1001     no-dot-imports • not in *_test.go
  staticcheck ST1005     use-error-string-format
  govet atomic           no-atomic-assign
  govet copylocks        no-sync-by-value
  govet structtag        no-invalid-struct-tags
  govet unreachable      no-unreachable-code
  revive argument-limit  max-params • max 4
  revive exported        no-repeated-package-name
                         use-doc-comment-format • 6 kinds
                         use-exported-comments • 6 kinds
  exclusions             files.exclude • 1 pattern

warn  2 differences
  revive string-of-int  it needs the types of the code,
                        which Serenity does not look at; go
                        vet finds the same
  exclusions            these match no file, left out:
                        examples$

info  only similar here: wrapcheck, govet bools
info  no match here, keep them in golangci-lint:
  bodyclose, errcheck, govet, ineffassign, staticcheck,
  unused, revive (1 rule)

  check    serenity check ./...
  similar  serenity migrate --similar --force
`},
		"a value of another type": {".golangci.yml", "\ufeffversion: \"2\"\r\nlinters: { default: none, enable: [lll], settings: { lll: { line-length: \"99\" } } }\r\n", Options{}, `done  created serenity.json from .golangci.yml, with 1 rule

  lll  max-line-length • max 120

warn  1 difference
  config  linters.settings.lll.line-length has the wrong
          type (string), left out

  check    serenity check ./...
`},
		"a list instead of a value": {"revive.toml", "enableAllRules = [1]\n[rule.dot-imports]\n", Options{}, `done  created serenity.json from revive.toml, with 1 rule

  dot-imports  no-dot-imports

warn  2 differences
  config     enableallrules has the wrong type (array), left
             out
  exit code  Revive exits with 0 even with issues; to keep
             that, set issues.failOn to never

  check    serenity check ./...
`},
		"excluded twice": {".golangci.yml", `version: "2"
linters:
  default: none
  enable: [mnd]
  exclusions: { rules: [{ path: '(.+)_test\.go', linters: [mnd] }] }
`, Options{}, `done  created serenity.json from .golangci.yml, with 1 rule

  mnd  no-magic-numbers • not in *_test.go

warn  1 difference
  mnd  it only looks at numbers in some places, and this
       rule anywhere

info  nothing else is on in .golangci.yml, so it can go

  check    serenity check ./...
`},
		"dry run": {"revive.toml", "\ufeff" + one, Options{DryRun: true, Again: "serenity migrate --dry-run --preset none"}, `info  would create serenity.json from revive.toml, with 2 rules

  dot-imports  no-dot-imports
  empty-block  no-empty-blocks

warn  2 differences
  empty-block  a block with a comment in it is fine here
  exit code    Revive exits with 0 even with issues; to keep
               that, set issues.failOn to never

info  nothing else is on in revive.toml, so it can go

  create   serenity migrate --preset none
`},
		"nothing left": {"revive.toml", "warning-code = 1\n" + one, Options{Output: "lint.json"}, `done  created lint.json from revive.toml, with 2 rules

  dot-imports  no-dot-imports
  empty-block  no-empty-blocks

warn  1 difference
  empty-block  a block with a comment in it is fine here

info  nothing else is on in revive.toml, so it can go

  check    serenity check -c lint.json ./...
`},
		"many": {".golangci.yml", many, Options{}, `done  created serenity.json from .golangci.yml, with 1 rule

  nakedret  no-bare-returns • max 31

info  no match here, keep them in golangci-lint:
  a, b, c, d, e, f, g, h, i, j, k, l, and 2 more (--verbose)

  check    serenity check ./...
`},
		"many, verbose": {".golangci.yml", many, Options{Verbose: true}, `done  created serenity.json from .golangci.yml, with 1 rule

  nakedret  no-bare-returns • max 31

info  no match here, keep them in golangci-lint:
  a, b, c, d, e, f, g, h, i, j, k, l, m, n

  check    serenity check ./...
`},
		"all": {".golangci.yml", "version: \"2\"\nlinters: { default: all, disable: [cyclop, depguard, errname, forbidigo, forcetypeassert, funlen, gocognit, goconst, gocyclo, gomodguard, gomodguard_v2, govet, lll, mnd, modernize, nestif, perfsprint, prealloc, predeclared, revive, staticcheck, unparam, whitespace, wrapcheck, gocritic] }\n", Options{}, `done  created serenity.json from .golangci.yml, with 1 rule

  nakedret  no-bare-returns • max 31

info  no match here, keep them in golangci-lint:
  the others that it turns on

  check    serenity check ./...
`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			writeFiles(t, ".", "a.go", "a_test.go", "mocks/m.go")

			if err := os.WriteFile(tt.file, []byte(tt.content), 0o644); err != nil {
				t.Fatal(err)
			}

			var out strings.Builder

			tt.opts.Preset, tt.opts.Format = "none", "pretty"
			if err := Run(&out, nil, tt.opts); err != nil {
				t.Fatal(err)
			}

			if out.String() != tt.want {
				t.Errorf("got\n%s\nwant\n%s", out.String(), tt.want)
			}

			if _, err := os.Stat("serenity.json"); (err == nil) == (tt.opts.DryRun || tt.opts.Output != "") {
				t.Errorf("serenity.json: %v", err)
			}
		})
	}
}

// A dry run says that there is a file to overwrite, and what does it.
func TestReportOfAnotherConfig(t *testing.T) {
	t.Chdir(t.TempDir())

	for path, content := range map[string]string{"revive.toml": "warningCode = 1\n[rule.dot-imports]\n", "serenity.json": "{}"} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for _, force := range []string{"", " --force"} {
		var out strings.Builder
		if err := Run(&out, nil, Options{
			Preset: "none", Format: "pretty", DryRun: true, Force: force != "", Again: "serenity migrate --dry-run" + force,
		}); err != nil {
			t.Fatal(err)
		}

		if want := `info  would overwrite serenity.json from revive.toml, with 1 rule

  dot-imports  no-dot-imports

info  nothing else is on in revive.toml, so it can go

  create   serenity migrate --force
`; out.String() != want {
			t.Errorf("got\n%s", out.String())
		}
	}
}

// With - the config goes to one place and the report to another.
func TestPrintsTheConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	writeFiles(t, ".", "a.go", "a_test.go")

	content := `[rule.import-alias-naming]
arguments = ["^[a-z]{2,}$"]
[rule.imports-blocklist]
arguments = ["log", "github.com/a/very-long-path-of-a-package", "github.com/b/very-long-path-of-a-package"]
exclude = ["TEST"]
`
	if err := os.WriteFile("revive.toml", []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, report strings.Builder
	if err := Run(&out, &report, Options{Output: Stdout, Preset: "none", Format: "pretty"}); err != nil {
		t.Fatal(err)
	}

	_, body, _ := strings.Cut(out.String(), "\n\t\"linter\"")
	if want := `: {
		"preset": "none",
		"rules": {
			"no-restricted-imports": {
				"severity": "warn",
				"packages": [
					"github.com/a/very-long-path-of-a-package",
					"github.com/b/very-long-path-of-a-package",
					"log"
				]
			},
			"use-import-alias-pattern": { "severity": "warn", "pattern": "^[a-z]{2,}$" }
		},
		"overrides": [
			{
				"files": ["*_test.go"],
				"rules": { "no-restricted-imports": "off" }
			}
		]
	}
}
`; body != want {
		t.Errorf("got the config%s", body)
	}

	if !strings.HasPrefix(report.String(), "done  printed a config from revive.toml, with 2 rules\n") {
		t.Errorf("got the report\n%s", report.String())
	}

	if files, _ := filepath.Glob("*"); !slices.Equal(files, []string{"a.go", "a_test.go", "revive.toml"}) {
		t.Errorf("the folder has %v", files)
	}
}
