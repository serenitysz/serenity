package rules

import (
	"math/rand/v2"
	"path"
	"slices"
	"strings"
	"testing"
)

// matchSlowly says the same as Glob with a pattern and a whole path, in the words of .gitignore. The names of file
// are those on the way, and folder is set when the last one is that of a folder.
func matchSlowly(pattern string, file []string, folder bool) bool {
	p := strings.TrimPrefix(pattern, "./")
	dirOnly := strings.HasSuffix(p, "/")
	p = strings.TrimSuffix(p, "/")

	if !strings.Contains(p, "/") {
		p = "**/" + p
	}

	segments := strings.Split(strings.TrimPrefix(p, "/"), "/")

	var match func(segments, names []string) bool

	match = func(segments, names []string) bool {
		switch {
		case len(segments) == 0:
			return len(names) == 0
		case segments[0] == "**" && len(segments) == 1:
			return true
		case segments[0] == "**":
			return match(segments[1:], names) || len(names) > 0 && match(segments, names[1:])
		case len(names) == 0:
			return false
		}

		ok, _ := path.Match(segments[0], names[0])

		return ok && match(segments[1:], names[1:])
	}

	// The pattern matches the file, or a folder on the way to it.
	for n := range len(file) + 1 {
		isFolder := n < len(file) || folder
		if (isFolder || !dirOnly && segments[len(segments)-1] != "**") && match(segments, file[:n]) {
			return true
		}
	}

	return false
}

// randomGlob returns a pattern out of a few names, so that it often matches.
func randomGlob(r *rand.Rand) string {
	names := []string{"a", "b", "*", "**", "a*", "[ab]", "?b"}
	pattern := []string{"", "/", "./"}[r.IntN(3)]

	for i := range 1 + r.IntN(4) {
		if i > 0 {
			pattern += "/"
		}

		pattern += names[r.IntN(len(names))]
	}

	return pattern + []string{"", "/"}[r.IntN(2)]
}

func randomPath(r *rand.Rand, most int) []string {
	names := make([]string, 1+r.IntN(most))
	for i := range names {
		names[i] = []string{"a", "b", "ab", "bb", "c", "*", "[ab]"}[r.IntN(7)]
	}

	return names
}

// covers reports whether a pattern matches a folder, and so all that is in it.
func covers(g Glob, folder []string) bool { return Globs{g}.Enter(folder...).Cover() }

func TestGlobsMatchAsSlowlyAsItGets(t *testing.T) {
	t.Parallel()

	r := rand.New(rand.NewPCG(1, 2))
	matched := 0

	for range 300_000 {
		pattern, file := randomGlob(r), randomPath(r, 6)
		g := CompileGlob(pattern)

		if got, want := g.Match(file), matchSlowly(pattern, file, false); got != want {
			t.Fatalf("%q matches the file %q: %v, want %v", pattern, file, got, want)
		} else if got {
			matched++
		}

		if got, want := covers(g, file), matchSlowly(pattern, file, true); got != want {
			t.Fatalf("%q matches the folder %q: %v, want %v", pattern, file, got, want)
		}

		if again := CompileGlob(g.String()); again.Match(file) != g.Match(file) || covers(again, file) != covers(g, file) {
			t.Fatalf("%q is %q as a text, which is not the same for %q", pattern, g, file)
		}
	}

	if matched < 50_000 {
		t.Errorf("only %d matched, so this says little", matched)
	}
}

// A pattern means the same from the folder of its config, from one above, and from one below.
func TestGlobsFromOtherFolders(t *testing.T) {
	t.Parallel()

	r := rand.New(rand.NewPCG(3, 4))

	for range 300_000 {
		g, folder, file := CompileGlob(randomGlob(r)), randomPath(r, 3), randomPath(r, 4)
		full := slices.Concat(folder, file)

		if above := CompileGlob(g.Under(folder).String()); above.Match(full) != g.Match(file) || covers(above, full) != covers(g, file) {
			t.Fatalf("%q in %q is %q from above, which is not the same for %q", g, folder, above, file)
		}

		var below Globs
		for _, g := range (Globs{g}).Enter(folder...) {
			below = append(below, CompileGlob(g.String()))
		}

		matching := slices.Collect(below.Enter(file[:len(file)-1]...).Matching(file[len(file)-1]))
		if got := len(matching) > 0; got != g.Match(full) || below.Enter(file...).Cover() != covers(g, full) {
			t.Fatalf("%q is %q in %q, which is not the same for %q", g, below, folder, file)
		}
	}
}

func TestGlobsInAFolder(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ pattern, folder, want string }{
		{"*.pb.go", "services/api", "*.pb.go"},
		{"gen/", "services/api", "gen/"},
		{"**/internal/gen", "services/api", "**/internal/gen"},
		{"services/api/internal/gen", "services/api", "internal/gen"},
		{"services/api/gen", "services/api", "/gen"},
		{"/services/api/gen/", "services/api", "/gen/"},
		{"./services/api/gen", "services/api", "/gen"},
		{"services/*/gen", "services/api", "/gen"},
		{"services/**/gen", "services/api", "gen"},
		{"services/api/gen/**", "services/api", "gen/**"},
		// It is about another folder.
		{"internal/gen", "services/api", ""},
		{"/api", "services/api", ""},
		{"services/web", "services/api", ""},
		{"services/*.go", "services/api", ""},
		// It can start here, or in a folder below.
		{"**/api/gen", "services/api", "**/api/gen /gen"},
		{"**/a/**/b", "a", "**/a/**/b b"},
		{"a/a/**/a/b", "a/a/a", "**/a/b /b"},
	} {
		var got []string
		for _, g := range (Globs{CompileGlob(tt.pattern)}).Enter(strings.Split(tt.folder, "/")...) {
			got = append(got, g.String())
		}

		if got := strings.Join(got, " "); got != tt.want {
			t.Errorf("%q in %q: got %q, want %q", tt.pattern, tt.folder, got, tt.want)
		}
	}

	for _, pattern := range []string{"services", "services/", "services/api", "api", "**/api/", "/services/a*", "services/**", "**", "*"} {
		if !covers(CompileGlob(pattern), []string{"services", "api"}) {
			t.Errorf("%q does not match services/api", pattern)
		}
	}
}

func TestGlobsUnderAFolder(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ pattern, folder, want string }{
		{"*.pb.go", "services/api", "*.pb.go"},
		{"internal/gen/", "services/api", "services/api/internal/gen/"},
		{"/gen", "services/api", "services/api/gen"},
		{"**/internal/gen", "services/api", "**/internal/gen"},
		// The name of a folder on the way is not one of the config.
		{"api", "services/api", "services/api/**/api"},
		{"**/api/gen", "services/api", "services/api/**/api/gen"},
		// The name of a folder is not a pattern.
		{"/gen", "a[1]/*", `a\[1]/\*/gen`},
	} {
		if got := CompileGlob(tt.pattern).Under(strings.Split(tt.folder, "/")).String(); got != tt.want {
			t.Errorf("%q under %q: got %q, want %q", tt.pattern, tt.folder, got, tt.want)
		}
	}
}

// Most folders change nothing, and then nothing is copied.
func TestGlobsDoNotAllocate(t *testing.T) {
	all := Globs{CompileGlob("*.pb.go"), CompileGlob("gen/"), CompileGlob("**/internal/mocks")}

	if n := testing.AllocsPerRun(100, func() {
		inside := all.Enter("services").Enter("api")
		for range inside.Matching("a.go") {
			t.Error("a.go is excluded")
		}

		if inside.Cover() {
			t.Error("the folder is excluded")
		}
	}); n != 0 {
		t.Errorf("a folder and a file take %v allocations", n)
	}
}
