package migrate

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// newTestProject returns a project with these files.
func newTestProject(t *testing.T, files ...string) *project {
	t.Helper()

	root := t.TempDir()
	writeFiles(t, root, files...)

	return newProject(root, root)
}

// any returns the files that some of the patterns match.
func (p *project) any(globs []string) fileSet {
	return p.set(func(i int) bool {
		return slices.ContainsFunc(globs, func(glob string) bool { return p.of(glob)[i] })
	})
}

func writeFiles(t *testing.T, root string, files ...string) {
	t.Helper()

	for _, file := range files {
		path := filepath.Join(root, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte("package p\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGlobs(t *testing.T) {
	t.Parallel()

	p := newTestProject(t,
		"a.go", "a_test.go", "api/v1/zz_generated.deepcopy.go", "api/v1/types.go", "api/v1/x.pb.go", "cmd/main.go",
		"cmd/tool/main.go", "examples/a/main.go", "examples/main.go", "internal/gen/a.go", "internal/gen/b/c_gen.go",
		"internal/latest/a.go", "internal/mocks/m.go", "internal/test/helper.go", "mocks/m.go", "pkg/api/a.go",
		"pkg/api/a_test.go", "pkg/apis/b.go", "pkg/config/config.go", "vendor/x/x.go", "testdata/a.go", "_x/a.go", "tools/tools.go",
	)

	if len(p.there) != 20 {
		t.Fatalf("got the files %v", p.there)
	}

	for _, tt := range []struct {
		expr  string
		kind  filter
		globs []string
	}{
		{`_test\.go$`, filter{}, []string{"*_test.go"}},
		{`_test\.go`, filter{}, []string{"*_test.go"}},
		{`_test.go`, filter{}, []string{"*_test.go"}},
		{`(.+)_test\.go`, filter{}, []string{"*_test.go"}},
		{`.*_test\.go$`, filter{}, []string{"*_test.go"}},
		{`(_test|_mock)\.go$`, filter{}, []string{"*_test.go", "*_mock.go"}},
		{`\.pb\.go$`, filter{}, []string{"*.pb.go"}},
		{`zz_generated.*\.go$`, filter{}, []string{"zz_generated*"}},
		{`zz_generated\.[a-z]+\.go$`, filter{}, []string{"zz_generated.*.go"}},
		{`(^|/)mocks/`, filter{}, []string{"mocks/"}},
		{`mocks/`, filter{}, []string{"mocks/"}},
		{`/mocks/`, filter{}, []string{"*/**/mocks/"}},
		{`^mocks/`, filter{}, []string{"/mocks/"}},
		{`^cmd/`, filter{}, []string{"/cmd/"}},
		{`^cmd/.*\.go$`, filter{}, []string{"/cmd/"}},
		{`cmd/`, filter{}, []string{"cmd/"}},
		{`test/`, filter{}, []string{"*test/"}},                   // internal/latest too
		{`pkg/api/`, filter{}, []string{"pkg/api/"}},              // not pkg/apis
		{`pkg/api`, filter{}, []string{"pkg/api*"}},               // pkg/apis too
		{`api/`, filter{}, []string{"api/"}},                      // also in pkg
		{`^(cmd|tools)/`, filter{}, []string{"/cmd/", "/tools/"}}, //
		{`^(pkg|internal)/(api|gen)/`, filter{}, []string{"pkg/api/", "pkg/gen/", "internal/api/", "internal/gen/"}},
		{`internal/.*_gen\.go$`, filter{}, []string{"internal/**/*_gen.go"}},
		{`internal/.*/b/`, filter{}, []string{"internal/**/b/"}},
		{`pkg/[^/]+/config\.go`, filter{}, []string{"pkg/*/config.go"}},
		{`(.+)\.go$`, filter{}, []string{"*.go"}},
		{`.*`, filter{}, []string{"*.go"}},
		{`(?i)_TEST\.go$`, filter{}, nil}, // no text says it all
		{`a+\.go$`, filter{}, nil},        //
		{`\bmocks\b`, filter{}, nil},      //
		{`[a-z]\.go$`, filter{}, nil},     //
		{`(^|/)examples($|/)`, filter{folder: true}, []string{"examples/"}},
		{`^examples$`, filter{folder: true}, nil}, // not examples/a
		{`gen`, filter{folder: true}, []string{"gen/"}},
		{`^pkg/api$`, filter{folder: true}, []string{"pkg/api/"}},
		{`^pkg/api`, filter{folder: true}, []string{"pkg/api*/"}},
		{globExpr("**/*_test.go"), filter{absolute: true}, []string{"*_test.go"}},
		{globExpr("**/api/**"), filter{absolute: true}, []string{"api/"}},
		{globExpr("**/pkg/api/*.go"), filter{absolute: true}, []string{"**/pkg/api/*.go"}},
		{globExpr("**/{mocks,gen}/**/*.go"), filter{absolute: true}, nil}, // not mocks/m.go
		{globExpr("**/{mocks,gen}/**"), filter{absolute: true}, []string{"mocks/", "gen/"}},
		{globExpr("**/main.go"), filter{absolute: true}, []string{"main.go"}},
		{globExpr("/cmd/*.go"), filter{absolute: true}, []string{"cmd/*.go"}},
	} {
		f := &tt.kind
		f.re = regexp.MustCompile(tt.expr)

		all := p.matched(f, f.re)

		got := p.globs(f, all)
		if !slices.Equal(got, tt.globs) {
			t.Errorf("%s: got %q, want %q", tt.expr, got, tt.globs)
		}

		if got != nil && !slices.Equal(p.any(got), all) {
			t.Errorf("%s: %q matches other files", tt.expr, got)
		}
	}
}

// The other linter can take the paths from another folder than the one of the new config.
func TestGlobsFromAnotherFolder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeFiles(t, root, "ci/x.go", "pay/gen/a.go", "pay/gen/deep/b.go", "pay/p.go", "gen/c.go")

	for _, tt := range []struct {
		root, base, expr string
		globs            []string
		absolute         bool
	}{
		{".", ".", `^gen/`, []string{"/gen/"}, false},
		{".", ".", `gen/`, []string{"gen/"}, false},
		{"pay", ".", `^pay/gen/`, []string{"/gen/"}, false},
		{"pay", ".", `^pay/gen/deep/`, []string{"gen/deep/"}, false},
		{"pay", ".", `gen/`, []string{"gen/"}, false},
		{"pay", ".", `^gen/`, nil, false},
		{".", "pay", `^gen/`, []string{"pay/gen/"}, false},
		{".", "pay", `^p\.go$`, []string{"pay/p.go"}, false},
		{".", "pay", `^.*/gen/`, nil, false}, // not its own gen/
		{".", "pay", `^.*gen/`, []string{"gen/"}, false},
		{".", "ci", `pay/gen/`, []string{"pay/gen/"}, false},
		{".", "ci", `^\.\./pay/gen/`, nil, false},
		{".", "ci", `^.*/gen/`, []string{"gen/"}, false},
		{".", "ci", globExpr("**/gen/**"), []string{"gen/"}, true},
		{".", "pay", globExpr("/gen/**"), []string{"pay/gen/"}, true}, // ${config-path}/gen/**
		{"pay", ".", globExpr("/pay/gen/*.go"), []string{"gen/*.go"}, true},
	} {
		p := newProject(filepath.Join(root, tt.root), filepath.Join(root, tt.base))
		f := &filter{re: regexp.MustCompile(tt.expr), absolute: tt.absolute}

		all := p.matched(f, f.re)
		if got := p.globs(f, all); !slices.Equal(got, tt.globs) || got != nil && !slices.Equal(p.any(got), all) {
			t.Errorf("%s of %s in %s: got %q, want %q", tt.expr, tt.base, tt.root, got, tt.globs)
		}
	}
}
