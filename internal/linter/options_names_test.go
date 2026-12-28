package linter

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/gittest"
	"github.com/serenitysz/serenity/internal/rules"
)

// foundIn returns the issues of a rule in files of a new folder, each one as "path: message", sorted.
func foundIn(t *testing.T, name string, set rules.RuleConfig, files map[string]string) []string {
	t.Helper()

	dir := writeFiles(t, files)

	issues, err := New(newConfig(rules.RuleSet{name: set}, false), Options{}).ProcessPath(dir)
	if err != nil {
		t.Fatal(err)
	}

	found := make([]string, len(issues))
	for i, issue := range issues {
		path, err := filepath.Rel(dir, issue.Path)
		if err != nil {
			t.Fatal(err)
		}

		found[i] = filepath.ToSlash(path) + ": " + rules.FormatMessage(issue)
	}

	slices.Sort(found)

	return found
}

// packages returns the names of those of names whose package a rule reports, each one in a folder x of its own.
func packages(t *testing.T, rule string, set rules.RuleConfig, names []string) []string {
	t.Helper()

	files := map[string]string{}
	for i, name := range names {
		files[fmt.Sprintf("%02d/x/a.go", i)] = "package " + name + "\n"
	}

	var found []string

	for _, issue := range foundIn(t, rule, set, files) {
		var i int
		if _, err := fmt.Sscanf(issue, "%d", &i); err != nil {
			t.Fatal(err)
		}

		found = append(found, names[i])
	}

	return found
}

func TestPackageNames_Settings(t *testing.T) {
	names := []string{
		"api", "common", "helpers", "interfaces", "misc", "miscellaneous", "models", "pkg", "shared", "types", "util",
		"utilities", "utils", "Utils", "UTIL", "util_test", "utilx", "lib", "store", "http", "errors", "rand", "parser",
		"template", "user_store", "userStore", "_x", "x1", "größe", "GRÖSSE", "main", "json",
	}
	vague := names[:15]

	for _, tt := range []struct {
		rule string
		set  rules.RuleConfig
		want []string
	}{
		{"no-vague-package-names", rules.RuleConfig{}, vague},
		{"no-vague-package-names", rules.RuleConfig{Allow: []any{}, Words: []string{}}, vague},
		{"no-vague-package-names", rules.RuleConfig{Allow: []any{"lib", "^api$", "util_test"}}, vague},
		{"no-vague-package-names", rules.RuleConfig{Allow: []any{"Utils"}}, slices.Concat(vague[:12], vague[14:])},
		{"no-vague-package-names", rules.RuleConfig{Allow: []any{"api", "util"}}, slices.Concat(vague[1:10], vague[11:14])},
		{"no-vague-package-names", rules.RuleConfig{Words: []string{"lib", "util"}}, slices.Concat(vague, []string{"lib"})},
		{"no-vague-package-names", rules.RuleConfig{Words: []string{"lib", "Store"}, Allow: []any{"lib"}}, slices.Concat(vague, []string{"store"})},

		{"no-std-package-names", rules.RuleConfig{}, []string{"http", "errors", "json"}},
		{"no-std-package-names", rules.RuleConfig{Kinds: []string{}}, nil},
		{"no-std-package-names", rules.RuleConfig{Kinds: []string{"common"}, Allow: []any{"json", "net/http"}}, []string{"http", "errors"}},
		{"no-std-package-names", rules.RuleConfig{Kinds: []string{"other"}}, []string{"types", "rand", "parser", "template"}},
		{"no-std-package-names", rules.RuleConfig{Kinds: []string{"other", "common"}, Allow: []any{"parser"}}, []string{"types", "http", "errors", "rand", "template", "json"}},

		{"use-package-name-format", rules.RuleConfig{}, []string{"Utils", "UTIL", "user_store", "userStore", "_x", "GRÖSSE"}},
		{"use-package-name-format", rules.RuleConfig{Pattern: "."}, nil},
		{"use-package-name-format", rules.RuleConfig{Pattern: `^[a-z]+(_[a-z]+)?$`}, []string{"Utils", "UTIL", "userStore", "_x", "x1", "größe", "GRÖSSE"}},
	} {
		if got := packages(t, tt.rule, tt.set, names); !slices.Equal(got, tt.want) {
			t.Errorf("%s with %+v: got %q, want %q", tt.rule, tt.set, got, tt.want)
		}
	}
}

func TestPackageNames_Messages(t *testing.T) {
	for _, tt := range []struct {
		rule       string
		set        rules.RuleConfig
		name, want string
	}{
		{"use-package-name-format", rules.RuleConfig{}, "user_store", `package name "user_store" should have no capital letters or underscores; use "userstore"`},
		{"use-package-name-format", rules.RuleConfig{Pattern: `^[^A-Z_]+$`}, "aB", `package name "aB" should have no capital letters or underscores; use "ab"`},
		{"use-package-name-format", rules.RuleConfig{Pattern: `^[a-z]+$`}, "aB", `package name "aB" does not match the configured pattern; use "ab"`},
		{"use-package-name-format", rules.RuleConfig{Pattern: `^[a-z]+$`}, "x_1", `package name "x_1" does not match the configured pattern`},
		{"use-package-name-format", rules.RuleConfig{Pattern: `^acme`}, "store", `package name "store" does not match the configured pattern`},
		{"no-std-package-names", rules.RuleConfig{Kinds: []string{"other"}}, "rand", `package name "rand" is that of "crypto/rand" in the standard library; use another one`},
	} {
		got := foundIn(t, tt.rule, tt.set, map[string]string{"x/a.go": "package " + tt.name + "\n"})
		if want := []string{"x/a.go: " + tt.want}; !slices.Equal(got, want) {
			t.Errorf("%s with %+v: got %q, want %q", tt.rule, tt.set, got, want)
		}
	}
}

// One file has the issue about the name that all files of a package have. It is never one that go build ignores,
// a test or a generated one, and these do not hide it from the others.
func TestPackageNames_OneFile(t *testing.T) {
	const (
		plain     = "package util\n"
		ignored   = "//go:build ignore\n\npackage util\n"
		generated = "// Code generated by x. DO NOT EDIT.\n\npackage util\n"
	)

	for _, tt := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"the first by name", map[string]string{"b.go": plain, "a.go": plain}, []string{"a.go"}},
		{"doc.go", map[string]string{"a.go": plain, "doc.go": plain}, []string{"doc.go"}},
		{"an ignored one first", map[string]string{"a.go": ignored, "b.go": plain, "c.go": plain}, []string{"b.go"}},
		{"an old tag", map[string]string{"a.go": "// +build ignore\n\npackage util\n", "b.go": plain}, []string{"b.go"}},
		{"a license above the tag", map[string]string{"a.go": "// Copyright Acme\n\n" + ignored, "b.go": plain}, []string{"b.go"}},
		{"another tag", map[string]string{"a.go": "//go:build !ignore\n\npackage util\n", "b.go": plain}, []string{"a.go"}},
		{"a generated one first", map[string]string{"a.go": generated, "b.go": plain}, []string{"b.go"}},
		{"a test first", map[string]string{"a_test.go": plain, "b.go": plain}, []string{"b.go"}},
		{"only ignored ones", map[string]string{"a.go": ignored, "b.go": ignored}, nil},
		{"only tests", map[string]string{"a_test.go": plain, "b_test.go": plain}, nil},
	} {
		var got []string

		for _, issue := range foundIn(t, "no-vague-package-names", rules.RuleConfig{}, tt.files) {
			path, _, _ := strings.Cut(issue, ":")
			got = append(got, path)
		}

		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

// The folder pkg of many projects has the packages for others, and can have files of its own.
func TestNoVaguePackageNames_Pkg(t *testing.T) {
	got := foundIn(t, "no-vague-package-names", rules.RuleConfig{}, map[string]string{
		"pkg/a.go":       "package pkg\n",
		"pkg/types/a.go": "package types\n",
		"lib/a.go":       "package pkg\n",
		"lib/pkg/a.go":   "package pkg\n",
	})
	want := []string{
		`lib/a.go: package name "pkg" says nothing of what the package is for; name it after that`,
		`pkg/types/a.go: package name "types" says nothing of what the package is for; name it after that`,
	}

	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestUseMatchingPackageName(t *testing.T) {
	const flagged = true

	tests := []struct {
		folder, name string
		want         bool
	}{
		{"store", "store", false},
		{"store", "storage", flagged},
		{"store", "Store", false},
		{"Store", "store", false},
		{"store", "main", false},
		{"store", "store_test", flagged}, // not in the file of a test
		{"stores", "store", flagged},
		{"mystore", "store", flagged},
		{"go-yaml", "yaml", false},
		{"yaml-go", "yaml", false},
		{"goyaml", "yaml", false},
		{"yaml", "goyaml", flagged},
		{"yaml.v3", "yaml", false},
		{"yaml@v1.2.3", "yaml", false},
		{"yaml@v1.2.3", "toml", false}, // a copy in the module cache
		{"user-store", "userstore", false},
		{"user_store", "userstore", false},
		{"user-store", "user_store", false},
		{"user-store", "store", false},
		{"user-store", "user", false},
		{"my-user-store", "userstore", false},
		{"my-user-store", "mystore", flagged},
		{"v2", "store", false},
		{"v10", "store", false},
		{"V3", "store", false},
		{"v2beta1", "store", false},
		{"vault", "store", flagged},
		{"apiv1", "store", false},
		{"api", "store", flagged},
		{"internal", "store", false},
		{"internals", "store", flagged},
		{"2fa", "auth", false},
		{"type", "types", false},
		{"a b", "store", false},
		{"größe", "größe", false},
		{"größe", "size", flagged},
		{"x", "y", flagged},
	}

	files, want := map[string]string{}, []string{}

	for i, tt := range tests {
		path := fmt.Sprintf("%02d/%s/a.go", i, tt.folder)
		files[path] = "package " + tt.name + "\n"

		if tt.want {
			want = append(want, fmt.Sprintf("%s: package %q is in the folder %q; give both the same name", path, tt.name, tt.folder))
		}
	}

	if got := foundIn(t, "use-matching-package-name", rules.RuleConfig{}, files); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The folder of a module can have any name, and so can those in allow.
func TestUseMatchingPackageName_Folders(t *testing.T) {
	files := map[string]string{
		"go.mod":         "module example.com/store\n",
		"a.go":           "package x\n",
		"b/b.go":         "package x\n",
		"b/c/c.go":       "package x\n",
		"gen/proto/p.go": "package x\n",
		"gen/d/e/e.go":   "package x\n",
		"mygen/f.go":     "package x\n",
	}

	for _, tt := range []struct {
		allow []any
		want  []string
	}{
		{nil, []string{"b/b.go", "b/c/c.go", "gen/d/e/e.go", "gen/proto/p.go", "mygen/f.go"}},
		{[]any{}, []string{"b/b.go", "b/c/c.go", "gen/d/e/e.go", "gen/proto/p.go", "mygen/f.go"}},
		{[]any{"gen"}, []string{"b/b.go", "b/c/c.go", "mygen/f.go"}},
		{[]any{"gen/d/", "/b/c"}, []string{"b/b.go", "gen/proto/p.go", "mygen/f.go"}},
		{[]any{"b", "mygen", "ge"}, []string{"gen/d/e/e.go", "gen/proto/p.go"}},
	} {
		var got []string

		for _, issue := range foundIn(t, "use-matching-package-name", rules.RuleConfig{Allow: tt.allow}, files) {
			path, _, _ := strings.Cut(issue, ":")
			got = append(got, path)
		}

		if !slices.Equal(got, tt.want) {
			t.Errorf("allow %v: got %q, want %q", tt.allow, got, tt.want)
		}
	}
}

func TestUseFileNamePattern(t *testing.T) {
	files := map[string]string{}
	for _, name := range []string{
		"store.go", "user_store.go", "user-store.go", "Store.go", "store.gen.go", "store_linux_test.go", "2fa.go",
		"user store.go", "größe.go", "a+b.go", "a@b.go", "-a.go",
	} {
		files["x/"+name] = "package x\n"
	}

	for _, tt := range []struct {
		pattern string
		want    []string
	}{
		{"", []string{"-a.go", "a+b.go", "a@b.go", "größe.go", "user store.go"}},
		{".", nil},
		{`^[a-z0-9_]+\.go$`, []string{
			"-a.go", "Store.go", "a+b.go", "a@b.go", "größe.go", "store.gen.go", "user store.go", "user-store.go",
		}},
		{`_|\+`, []string{
			"-a.go", "2fa.go", "Store.go", "a@b.go", "größe.go", "store.gen.go", "store.go", "user store.go", "user-store.go",
		}},
	} {
		want := make([]string, len(tt.want))
		for i, name := range tt.want {
			want[i] = fmt.Sprintf("x/%s: file name %q does not match the configured naming pattern", name, name)
		}

		if got := foundIn(t, "use-file-name-pattern", rules.RuleConfig{Pattern: tt.pattern}, files); !slices.Equal(got, want) {
			t.Errorf("pattern %q: got %q, want %q", tt.pattern, got, want)
		}
	}
}

func TestUseFileHeader(t *testing.T) {
	const year, two = `^// Copyright \d+ Acme$`, `^// Copyright \d+ Acme\n// All rights reserved\.$`

	for name, tt := range map[string]struct {
		pattern, src string
		ok           bool
	}{
		"no pattern":                {"", "package p\n", true},
		"nothing":                   {year, "package p\n", false},
		"a line":                    {year, "// Copyright 2026 Acme\n\npackage p\n", true},
		"the doc of the package":    {year, "// Copyright 2026 Acme\npackage p\n", true},
		"more after it":             {year, "// Copyright 2026 Acme\n// All rights reserved.\n\npackage p\n", true},
		"more in the line":          {year, "// Copyright 2026 Acme and others\n\npackage p\n", false},
		"after a build line":        {year, "//go:build linux\n\n// Copyright 2026 Acme\n\npackage p\n", true},
		"below the package":         {year, "package p\n\n// Copyright 2026 Acme\n", false},
		"two lines":                 {two, "// Copyright 2026 Acme\n// All rights reserved.\n\npackage p\n", true},
		"one of two lines":          {two, "// Copyright 2026 Acme\n\npackage p\n", false},
		"CRLF":                      {two, "// Copyright 2026 Acme\r\n// All rights reserved.\r\n\r\npackage p\r\n", true},
		"byte order mark":           {year, "\ufeff// Copyright 2026 Acme\n\npackage p\n", true},
		"a block":                   {`^ \* Copyright \d+ Acme$`, "/*\n * Copyright 2026 Acme\n */\n\npackage p\n", true},
		"not at the start of lines": {`Acme`, "// Copyright 2026 Acme and others\n\npackage p\n", true},
		"without capital letters":   {`(?i)copyright`, "// COPYRIGHT 2026 Acme\n\npackage p\n", true},
	} {
		lines, _ := found(t, "use-file-header", rules.RuleConfig{Pattern: tt.pattern}, tt.src)
		if ok := len(lines) == 0; ok != tt.ok || !ok && !slices.Equal(lines, []uint32{1}) {
			t.Errorf("%s: got the lines %v, want one %t", name, lines, !tt.ok)
		}
	}
}

func TestUseCommentSpacing_Allow(t *testing.T) {
	const src = `package p

//mytool this is for a tool
//my this is not for one
//TODO this can be allowed too
//größe this is the size
`

	for _, tt := range []struct {
		allow []any
		want  []uint32
	}{
		{nil, []uint32{3, 4, 5, 6}},
		{[]any{}, []uint32{3, 4, 5, 6}},
		{[]any{"mytool"}, []uint32{4, 5, 6}},
		{[]any{"my"}, []uint32{5, 6}},
		{[]any{"TODO", "größe", "tool"}, []uint32{3, 4}},
		{[]any{"//my", " my", "My", "^my"}, []uint32{3, 4, 5, 6}},
	} {
		if got, _ := found(t, "use-comment-spacing", rules.RuleConfig{Allow: tt.allow}, src); !slices.Equal(got, tt.want) {
			t.Errorf("allow %v: got the lines %v, want %v", tt.allow, got, tt.want)
		}
	}
}

func TestUseCommentSpacing_Fixes(t *testing.T) {
	for name, tt := range map[string]struct{ src, want string }{
		"doc comments": { // as gofmt writes them
			"package p\n\n//f is a function that is not used.\n//It is here for the test.\nfunc f() {}\n",
			"package p\n\n// f is a function that is not used.\n// It is here for the test.\nfunc f() {}\n",
		},
		"CRLF": {
			"package p\r\n\r\nvar a = 1 //the first one\r\n//the end is here\r\n",
			"package p\r\n\r\nvar a = 1 // the first one\r\n// the end is here\r\n",
		},
		"a byte order mark": {"\ufeff//this is a package\npackage p\n", "\ufeff// this is a package\npackage p\n"},
		"no last line end":  {"package p //this is the end", "package p // this is the end"},
		"no other bytes": {
			"package p\n\nvar a = \"//this is a text\" //größe of the 世界 is it \n",
			"package p\n\nvar a = \"//this is a text\" // größe of the 世界 is it \n",
		},
	} {
		dir := writeSources(t, map[string]string{"a.go": tt.src})
		set := newConfig(rules.RuleSet{"use-comment-spacing": {Severity: "warn"}}, false)

		if _, err := New(set, Options{Write: true}).ProcessPath(dir); err != nil {
			t.Fatal(err)
		}

		if got, _ := os.ReadFile(filepath.Join(dir, "a.go")); string(got) != tt.want {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}

// The names to use follow the initialisms of another rule, which can be off.
func TestUseLowercaseLocals_Initialisms(t *testing.T) {
	const src = "package p\n\nfunc f(UserId, URLPath, AcmeKey, ID int) {}\n"

	for _, tt := range []struct {
		set  rules.RuleSet
		want []string
	}{
		{rules.RuleSet{"use-initialisms": {Severity: "warn"}}, []string{"userID", "urlPath", "acmeKey", "id"}},
		{rules.RuleSet{"use-initialisms": {Severity: "warn", Words: []string{"ACME"}}}, []string{"userID", "urlPath", "acmeKey", "id"}},
		{rules.RuleSet{"use-initialisms": {Severity: "warn", Allow: []any{"ID", "URL"}}}, []string{"userId", "urlPath", "acmeKey", "id"}},
		{rules.RuleSet{"use-initialisms": {Off: true}}, []string{"userId", "urlPath", "acmeKey", "id"}},
		{rules.RuleSet{}, []string{"userId", "urlPath", "acmeKey", "id"}},
	} {
		set := maps.Clone(tt.set)
		set["use-lowercase-locals"] = rules.RuleConfig{Severity: "warn"}

		issues, _ := lintSources(t, map[string]string{"a.go": src}, newConfig(set, false), Options{})

		var got []string

		for _, issue := range issues {
			if issue.ID == rules.UseLowercaseLocalsID {
				_, better, _ := strings.Cut(rules.FormatMessage(issue), ", as ")
				got = append(got, strings.Trim(better, `"`))
			}
		}

		if !slices.Equal(got, tt.want) {
			t.Errorf("%+v: got %q, want %q", tt.set, got, tt.want)
		}
	}
}

// Three rules can report the same name. They have to say the same better one, and it has to be fine for all of them.
func TestNames_SuggestionsAgree(t *testing.T) {
	places := map[string]string{
		"a variable":               "func f() { NAME := 1; println(NAME) }",
		"a constant":               "func f() { const NAME = 1 }",
		"the name of a loop":       "func f() { for NAME := range 3 { println(NAME) } }",
		"a parameter":              "func f(NAME int) {}",
		"a result":                 "func f() (NAME int) { return 1 }",
		"a receiver":               "func (NAME *t) f() {}",
		"one of a literal":         "var f = func(NAME int) {}",
		"one of a type":            "type f func(NAME int)",
		"one of an interface":      "type i interface{ f(NAME int) }",
		"one of a C function":      "func f(NAME int)",
		"a field":                  "type s struct{ NAME int }",
		"a field in a function":    "func f() { type s struct{ NAME int } }",
		"a type":                   "type NAME int",
		"a type in a function":     "func f() { type NAME int }",
		"a type parameter":         "func f[NAME any]() {}",
		"a function":               "func NAME() {}",
		"a package-level var":      "var NAME = 1",
		"a package-level constant": "const NAME = 1",
	}
	names := []string{
		"MAX_RETRIES", "Max_Retries", "max_retries", "USER_ID", "User_Id", "UserId", "userId", "HTTP_URL", "HttpUrl", "Url",
		"Ids", "IDS_OF", "HTTPServerId", "X_1", "T_A", "KB_S", "TLS_1_3", "Version_1_2", "Utf8Name", "A_ROW", "ID_", "ÉTÉ_Url",
	}

	set := newConfig(warn("use-go-naming", "use-initialisms", "use-lowercase-locals"), false)

	for place, code := range places {
		for _, name := range names {
			better := suggestions(t, set, strings.ReplaceAll(code, "NAME", name))
			if len(better) != 1 {
				t.Errorf("%s in %s: got %q, want one name", name, place, better)
				continue
			}

			if again := suggestions(t, set, strings.ReplaceAll(code, "NAME", better[0])); len(again) > 0 {
				t.Errorf("%s in %s: got %q, and then %q", name, place, better, again)
			}
		}
	}
}

// suggestions returns the names that the issues in a file say to use, each one once.
func suggestions(t *testing.T, cfg *rules.Config, code string) (names []string) {
	t.Helper()

	issues, _ := lintSources(t, map[string]string{"a.go": "package p\n\n" + code + "\n"}, cfg, Options{})
	for _, issue := range issues {
		message := rules.FormatMessage(issue)
		names = append(names, strings.Trim(message[strings.LastIndexByte(message, ' '):], ` "`))
	}

	slices.Sort(names)

	return slices.Compact(names)
}

// A go.mod in the folder changes what is found there, also when the version of Go in it is the same.
func TestUseMatchingPackageName_Cache(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	const mod = "module a\n\ngo 1.26\n"

	dir := writeFiles(t, map[string]string{"go.mod": mod, "in/a.go": "package p\n"})
	inner := filepath.Join(dir, "in", "go.mod")

	for _, step := range []struct {
		name string
		do   func() error
		want int
	}{
		{"nothing", func() error { return nil }, 1},
		{"a go.mod in the folder", func() error { return os.WriteFile(inner, []byte(mod), 0o644) }, 0},
		{"none in it", func() error { return os.Remove(inner) }, 1},
	} {
		if err := step.do(); err != nil {
			t.Fatal(err)
		}

		for _, from := range []string{"the files", "the cache"} {
			got := countIssues(t, newConfig(warn("use-matching-package-name"), true), Options{}, filepath.Join(dir, "in"))
			if got != step.want {
				t.Errorf("after %s, from %s: got %d issues, want %d", step.name, from, got, step.want)
			}
		}
	}
}

// What a file has decides what is found in another one, which the cache must not keep.
func TestNoConfusingNames_InAnotherFile(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	dir := writeFiles(t, map[string]string{"a.go": "package p\n\nfunc readUrl() {}\n", "b.go": "package p\n"})
	write := func(text string) func() error {
		return func() error { return os.WriteFile(filepath.Join(dir, "b.go"), []byte(text), 0o644) }
	}

	for _, step := range []struct {
		name string
		do   func() error
		want int
	}{
		{"nothing", func() error { return nil }, 0},
		{"a twin", write("package p\n\nfunc readURL() {}\n"), 1},
		{"a twin of a type", write("package p\n\nfunc (t T) readURL() {}\n"), 0},
		{"a twin with types", write("package p\n\nfunc readURL[T any](t T) {}\n"), 1},
		{"a twin in a comment", write("package p\n\n/*\nfunc readURL() {}\n*/\n"), 0},
		{"a twin in a string", write("package p\n\nconst s = `\nfunc readURL() {}\n`\n"), 0},
		{"a twin in another package", write("package p_test\n\nfunc readURL() {}\n"), 0},
		{"a variable", write("package p\n\nvar readURL = func() {}\n"), 0},
		{"a file that does not parse", write("package p\n\nfunc readURL() {\n"), 0},
		{"a generated file", write("// Code generated by x. DO NOT EDIT.\n\npackage p\n\nfunc readURL() {}\n"), 0},
	} {
		if err := step.do(); err != nil {
			t.Fatal(err)
		}

		for _, from := range []string{"the files", "the cache"} {
			issues, err := New(newConfig(warn("no-confusing-names"), true), Options{}).ProcessPath(dir)
			if err != nil {
				t.Fatal(err)
			}

			got := slices.DeleteFunc(issues, func(issue rules.Issue) bool { return issue.ID == rules.ParseErrorID })
			if len(got) != step.want {
				t.Errorf("after %s, from %s: got %d issues, want %d", step.name, from, len(got), step.want)
			}
		}
	}
}

// The issues about a whole package are on one of its files, and are not new when that is another one.
func TestChanges_NamesOfThePackage(t *testing.T) {
	const pkg, twin = "package utils\n", "package utils\n\nfunc readURL() {}\n"

	for name, tt := range map[string]struct {
		before, after map[string]string // "" removes a file
		want          []string
	}{
		"a file before the first":    {map[string]string{"b.go": pkg}, map[string]string{"a.go": pkg}, nil},
		"a file after the first":     {map[string]string{"b.go": pkg}, map[string]string{"c.go": pkg}, nil},
		"the first file goes":        {map[string]string{"a.go": pkg, "b.go": pkg}, map[string]string{"a.go": ""}, nil},
		"the first file moves":       {map[string]string{"a.go": pkg}, map[string]string{"a.go": "", "b.go": pkg}, nil},
		"the first file changes":     {map[string]string{"a.go": pkg, "b.go": pkg}, map[string]string{"a.go": pkg + "\nvar N int\n"}, nil},
		"a new package":              {map[string]string{"a/a.go": pkg}, map[string]string{"utils/b.go": pkg}, []string{"utils/b.go:1 no-vague-package-names"}},
		"another name":               {map[string]string{"utils/a.go": "package utils2\n"}, map[string]string{"utils/a.go": pkg}, []string{"utils/a.go:1 no-vague-package-names"}},
		"a twin in a file before it": {map[string]string{"b.go": twin}, map[string]string{"a.go": strings.Replace(twin, "URL", "Url", 1)}, []string{"a.go:3 no-confusing-names"}},
		"a twin in a file after it":  {map[string]string{"a.go": strings.Replace(twin, "URL", "Url", 1)}, map[string]string{"b.go": twin}, []string{"a.go:3 no-confusing-names"}},
		"a file with two twins":      {map[string]string{"b.go": twin + "\nfunc readUrl() {}\n"}, map[string]string{"a.go": pkg}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := gittest.New(t)
			t.Setenv("SERENITY_CACHE_DIR", t.TempDir())
			r.Commit(tt.before)

			for file, text := range tt.after {
				if text != "" {
					r.Write(map[string]string{file: text})
				} else if err := os.Remove(filepath.Join(r.Dir, file)); err != nil {
					t.Fatal(err)
				}
			}

			for _, from := range []string{"the files", "the cache"} {
				got := slices.DeleteFunc(newIssues(r, 1, Options{}), func(issue string) bool {
					return !strings.Contains(issue, "-names") && !strings.Contains(issue, "-package-name")
				})
				if !slices.Equal(got, tt.want) {
					t.Errorf("from %s: got %q, want %q", from, got, tt.want)
				}
			}
		})
	}
}
