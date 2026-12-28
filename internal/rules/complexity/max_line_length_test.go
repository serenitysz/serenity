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

	fits := "// x " + strings.Repeat("x", limit-5)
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
		{"carriage returns", "package p\r\n" + fits + "\r\n" + long + "\r\n" + fits + "\r\n", []uint32{22}},
		{"a byte order mark counts", "\ufeffpackage p // 90123456\n", []uint32{22}},
		{"last line without a line feed", "package p\n" + long, []uint32{22}},
		{"last line at the limit", "package p\n" + fits, nil},
		{"last line with a line feed", "package p\n" + fits + "\n", nil},
		{"last line over the limit", "package p\n" + long + "\n", []uint32{22}},
		{"characters, not bytes", "package p\n// é " + strings.Repeat("é", limit-5) + "\n", nil},
		{"too many characters", "package p\n// é " + strings.Repeat("é", limit-4) + "\n", []uint32{21}},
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
			runner := rules.Runner{File: file, Fset: fset, Src: []byte(tc.src), Issues: &issues}
			runner.Run([]rules.Rule{{Check: MaxLineLength(limit, 1, nil)}}, file)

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

// The columns are in bytes and cover the characters over the limit.
func TestMaxLineLength_Columns(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		line       string
		tabWidth   int
		start, end uint32
	}{
		{"// 45 78901", 1, 11, 12},
		{"// é5 78901", 1, 12, 13},
		{"// 45 7890éé\r", 1, 11, 15},
		{"\tvar a = 1", 4, 8, 11},
		{"var a\t\t= 1", 4, 7, 11}, // the second tab starts within the limit
		{"// é\t8901", 4, 9, 11},
	} {
		src := "package p\n" + tc.line + "\n"
		fset := token.NewFileSet()

		file, err := parser.ParseFile(fset, "x.go", src, 0)
		if err != nil {
			t.Fatal(err)
		}

		var issues []rules.Issue
		runner := rules.Runner{File: file, Fset: fset, Src: []byte(src), Issues: &issues}
		runner.Run([]rules.Rule{{Check: MaxLineLength(10, tc.tabWidth, nil)}}, file)

		if len(issues) != 1 || issues[0].Line != 2 || issues[0].Column != tc.start || issues[0].EndColumn != tc.end {
			t.Errorf("%q: got %+v, want columns %d to %d", tc.line, issues, tc.start, tc.end)
		}
	}
}
