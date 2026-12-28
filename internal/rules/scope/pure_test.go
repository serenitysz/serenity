package scope_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// A function that changes what it gets, or that looks at files, may give something else the next time.
func TestIsPure(t *testing.T) {
	t.Parallel()

	const header = `package a

import (
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	str "strings"
	"unicode/utf8"

	"example.com/bytes"
)

var _ = `

	for src, want := range map[string]bool{
		`a + b[i]*2`:                          true,
		`len(a) > max(b, 1)`:                  true,
		`[]byte(a)[0]`:                        true,
		`str.Replace(a, "b", "c", 1)`:         true,
		`slices.Index(slices.Clone(a), b)`:    true,
		`filepath.Join(a, b)`:                 true,
		`utf8.RuneLen(a)`:                     true,
		`a.IsReady() && b.Name() != ""`:       true,
		`slices.Compact(a)`:                   false,
		`slices.Delete(a, 0, 1)`:              false,
		`(slices.Replace)(a, 0, 1, b)`:        false,
		`len(slices.Insert(a, 0, b))`:         false,
		`maps.Copy`:                           true, // only a call does something
		`f(maps.Copy)`:                        false,
		`filepath.Glob(a)`:                    false,
		`filepath.WalkDir(a, b)`:              false,
		`reflect.Copy(a, b)`:                  false,
		`utf8.EncodeRune(a, b)`:               false,
		`strings.Replace(a, "b", "c", 1)`:     false, // another package, or a variable
		`bytes.Clone(a)`:                      false,
		`next()`:                              false,
		`a.Next()`:                            false,
		`<-a`:                                 false,
		`func() int { return 1 }`:             false,
		`append(a, b)`:                        false,
		`a.Is(b) || str.HasPrefix(next(), a)`: false,
	} {
		fset := token.NewFileSet()

		file, err := parser.ParseFile(fset, "a.go", header+src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(src, err)
		}

		value := file.Decls[len(file.Decls)-1].(*ast.GenDecl).Specs[0].(*ast.ValueSpec).Values[0]

		if got := scope.IsPure(&rules.Runner{File: file, Fset: fset}, value); got != want {
			t.Errorf("%s: pure %t, want %t", src, got, want)
		}
	}
}
