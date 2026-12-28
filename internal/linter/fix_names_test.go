package linter

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// newNames returns the names that a fix writes and that the code it replaces does not have.
func newNames(src string, fix *rules.Edit) (names []string) {
	var was, is strings.Builder

	for e := fix; e != nil; e = e.Next {
		was.WriteString(src[e.Start:e.End] + "\n")
		is.WriteString(e.Text + "\n")
	}

	had, before := namesIn(was.String()), ""

	for _, text := range tokens(is.String()) {
		if token.IsIdentifier(text) && before != "." && !had[text] && !slices.Contains(names, text) {
			names = append(names, text)
		}

		before = text
	}

	return names
}

func namesIn(src string) map[string]bool {
	names := map[string]bool{}

	for _, text := range tokens(src) {
		if token.IsIdentifier(text) {
			names[text] = true
		}
	}

	return names
}

// hidings are ways to give a name another meaning where a fix is, at an offset of file name.
var hidings = map[string]func(src map[string]string, name string, at int, hidden string){
	"in the file": func(src map[string]string, name string, _ int, hidden string) {
		src[name] += "\nfunc " + hidden + "() {}\n"
	},
	"in another file": func(src map[string]string, name string, _ int, hidden string) {
		clause, _, _ := clauseOf(src[name])
		src["z_hides.go"] = clause + "\n\nfunc " + hidden + "() {}\n"
	},
	"as a type of another file": func(src map[string]string, name string, _ int, hidden string) {
		clause, _, _ := clauseOf(src[name])
		src["a_hides.go"] = clause + "\n\ntype (\n\t" + hidden + " struct{ next *" + hidden + " }\n)\n"
	},
	"as an import": func(src map[string]string, name string, _ int, hidden string) {
		if _, _, end := clauseOf(src[name]); !hasImport(src[name], hidden) {
			src[name] = src[name][:end] + "\n\nimport \"example.com/" + hidden + "\"\n" + src[name][end:] + "\nvar _ " + hidden + ".T\n"
		}
	},
	"as a variable": func(src map[string]string, name string, at int, hidden string) {
		if _, body := functionAt(src[name], at); body > 0 {
			src[name] = src[name][:body] + " " + hidden + " := 0; _ = " + hidden + "; " + src[name][body:]
		}
	},
	"as a parameter": func(src map[string]string, name string, at int, hidden string) {
		if params, _ := functionAt(src[name], at); params > 0 {
			src[name] = src[name][:params] + hidden + " struct{}, " + src[name][params:]
		}
	},
}

// hasImport reports whether a file imports something as name, or all the names of a package.
func hasImport(src, name string) bool {
	file, _ := parser.ParseFile(token.NewFileSet(), "", src, parser.ImportsOnly)

	return slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool {
		known := rules.ImportName(spec)
		return known == name || known == "."
	})
}

// functionAt returns the offsets after the parentheses and the brace that open the outermost function at an
// offset, or zeros outside of any.
func functionAt(src string, at int) (params, body int) {
	file, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution)
	if err != nil {
		return 0, 0
	}

	for _, decl := range file.Decls {
		if int(decl.Pos()-file.FileStart) > at || at > int(decl.End()-file.FileStart) {
			continue
		}

		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
			return int(fn.Type.Params.Opening - file.FileStart + 1), int(fn.Body.Lbrace - file.FileStart + 1)
		}
	}

	return 0, 0
}

// A fix that writes a name has to know what it means there.
func TestFixesWhereTheirNamesAreHidden(t *testing.T) {
	t.Parallel()

	all := fixtures(t)
	library := goldenLibrary(t)

	for _, f := range sampled(all) {
		l := New(f.cfg, Options{Write: true, Unsafe: true})

		for _, issue := range lint(t, New(f.cfg, Options{}), f.src) {
			name := baseName(issue.Path)

			for _, hidden := range newNames(f.src[name], issue.Fix) {
				for _, how := range slices.Sorted(maps.Keys(hidings)) {
					src := maps.Clone(f.src)
					hidings[how](src, name, int(issue.Fix.Start), hidden)

					t.Run(f.name+"/"+hidden+" "+how, func(t *testing.T) {
						checkFixesOf(t, l, src, library)
					})
				}
			}
		}
	}
}

// The names of a file say nothing, so any two of them can be the same as long as it compiles.
func TestFixesWithOtherNames(t *testing.T) {
	t.Parallel()

	const tries = 12 // for each folder

	all := fixtures(t)
	library := goldenLibrary(t)

	for i, f := range all {
		l := New(f.cfg, Options{Write: true, Unsafe: true})
		if !hasFixes(t, f) {
			continue
		}

		rng := rand.New(rand.NewPCG(uint64(i), 1))
		names := map[string]bool{}

		for _, src := range f.src {
			maps.Copy(names, namesIn(src))
		}

		sorted := slices.Sorted(maps.Keys(names))
		wasWrong, _ := library.Describe(f.src)

		for range tries {
			from, to := sorted[rng.IntN(len(sorted))], sorted[rng.IntN(len(sorted))]

			src := map[string]string{}
			for name, text := range f.src {
				src[name] = renamed(text, from, to)
			}

			if isWrong, _ := library.Describe(src); len(isWrong) > len(wasWrong) {
				continue
			}

			t.Run(f.name+"/"+from+" to "+to, func(t *testing.T) {
				checkFixesOf(t, l, src, library)
			})
		}
	}
}

func renamed(src, from, to string) string {
	var b strings.Builder

	last := 0

	for at, text := range tokens(src) {
		if text == from {
			b.WriteString(src[last:at] + to)
			last = at + len(from)
		}
	}

	return b.String() + src[last:]
}
