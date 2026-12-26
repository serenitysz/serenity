package complexity

import (
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

func TestMaxLineLength(t *testing.T) {
	t.Parallel()

	const limit = 20

	fits := "// " + strings.Repeat("x", limit-3)
	long := fits + "yy"

	for _, tc := range []struct {
		name string
		src  string
		want []uint32 // the length of each line reported
	}{
		{"short lines", "package p\n\n\nvar a = 1\n", nil},
		{"at the limit", "package p\n" + fits + "\nvar a = 1\n", nil},
		{"over the limit", "package p\n" + long + "\n" + long + "\nvar a = 1\n", []uint32{22, 22}},
		{"first line", "package p " + fits + "\nvar a = 1\n", []uint32{30}},
		{"a carriage return counts", "package p\r\n" + fits + "\r\nvar a = 1\r\n", []uint32{21}},
		{"a byte order mark counts", "\ufeffpackage p // 90123456\n", []uint32{25}},
		{"last line without a line feed", "package p\n" + long, []uint32{22}},
		// The final line feed counts in the length of the last line, except after a //line
		// directive, where the end of the file has another line number.
		{"last line at the limit", "package p\n" + fits, nil},
		{"last line with a line feed", "package p\n" + fits + "\n", []uint32{21}},
		{"last line after a directive", "package p\n//line a.go:90\n" + fits + "\n", nil},
		{"over the limit after a directive", "package p\n//line a.go:90\n" + long + "\nvar a = 1\n", []uint32{22}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fset := token.NewFileSet()
			fset.AddFile("before.go", fset.Base(), 100)

			file, err := parser.ParseFile(fset, "x.go", tc.src, 0)
			if err != nil {
				t.Fatal(err)
			}

			var issues []rules.Issue
			rule := CheckMaxLineLengthRule{Limit: limit}
			rule.Run(&rules.Runner{File: file, Fset: fset, Src: []byte(tc.src), Issues: &issues}, file)

			var got []uint32
			for _, issue := range issues {
				got = append(got, issue.ArgInt2)
			}

			if !slices.Equal(got, tc.want) {
				t.Errorf("got lengths %v, want %v", got, tc.want)
			}
		})
	}
}
