package scope_test

import (
	"go/parser"
	"go/token"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

func TestUsesPackage(t *testing.T) {
	t.Parallel()

	for src, want := range map[string]bool{
		"func f() { fmt.Println() }":                                     true,
		"func f() { fmt .Println() }":                                    true,
		"func f() { fmt. /* c */ Println() }":                            true,
		"var _ fmt.Stringer":                                             true,
		"func f(a fmt.Stringer, fmt int) {}":                             true,
		"func f(fmt T) { fmt.Println() }\n\nfunc g() { fmt.Println() }":  true,
		"func f() { fmt.Println(); fmt := g(); fmt.h() }":                true,
		"func f(fmt T) { fmt.Println() }":                                false,
		"func f() { fmt := g(); fmt.h() }":                               false,
		"func f() { a.fmt.Println() }":                                   false,
		"func f() { fmt() }":                                             false,
		"func f() { fmts.Println() }":                                    false,
		"// fmt.Println\nfunc f() { g(\"fmt.Println\", `fmt.Println`) }": false,
		"func (fmt T) f() { fmt.Println() }":                             false,
		"":                                                               false,
	} {
		fset := token.NewFileSet()

		file, err := parser.ParseFile(fset, "a.go", "package a\n\n"+src+"\n", parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}

		runner := &rules.Runner{File: file, Src: []byte("package a\n\n" + src + "\n"), Fset: fset}
		if got := scope.UsesPackage(runner, "fmt"); got != want {
			t.Errorf("got %v for %s", got, src)
		}
	}
}
