package rules

import (
	"math"
	"testing"
)

func TestAppendMessage(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		message string
		issue   Issue
		want    string
	}{
		{"plain", Issue{}, "plain"},
		{"%1 and %2, %a and %b", Issue{ArgStr1: PackContext2(`a"`, "é\n")}, `"a\"" and "é\n", a" and é`},
		{"%a or %b", Issue{ArgStr1: PackContext2("db.\r\n\t\tUsers.\n\tAll", "f(a,\n\n\t\tb)")}, "db.Users.All or f(a, b)"},
		{"%a or %b", Issue{ArgStr1: PackContext2("a\x1b[2J\nb", "c\a")}, "a␛[2J b or c␇"},
		{"%n of %m", Issue{ArgInt1: 7, ArgInt2: math.MaxUint32}, "7 of 4294967295"},

		{"fn[ %1] has[ %2][ #%n][ of %m] args", Issue{}, "fn has args"},
		{"fn[ %1] has[ %2][ #%n][ of %m] args", Issue{ArgStr1: "F"}, `fn "F" has args`},
		{"fn[ %a] has[ %b][ #%n][ of %m] args", Issue{ArgStr1: PackContext2("F", "x"), ArgInt1: 1, ArgInt2: 2}, "fn F has x #1 of 2 args"},
		{"x[ for %1 in %2]", Issue{ArgStr1: "a"}, "x"},
		{"x[ for %1 in %2]", Issue{ArgStr1: PackContext2("", "b")}, "x"},

		{"is {a|b %1|c}.", Issue{ArgStr1: "x"}, "is a."},
		{"is {a|b %1|c}.", Issue{ArgStr1: "x", ArgInt1: 1}, `is b "x".`},
		{"is {a|b %1|c}.", Issue{ArgStr1: "x", ArgInt1: 2}, "is c."},
		{"is {a|b %1|c}.", Issue{ArgInt1: math.MaxUint32}, "is ."}, // no rule reports it
		{"{a|b}[ %1]{c|d}", Issue{ArgStr1: "x", ArgInt1: 1}, `b "x"d`},
	} {
		if got := string(appendParts(nil, parseMessage(tt.message), &tt.issue)); got != tt.want {
			t.Errorf("%s with %+v: got %s, want %s", tt.message, tt.issue, got, tt.want)
		}
	}

	if got := FormatMessage(Issue{ID: math.MaxUint16}); got != "unknown rule (id 65535)" {
		t.Errorf("without a rule: got %s", got)
	}
}

func TestAppendMessageDoesNotAllocateWithRoom(t *testing.T) {
	issue := Issue{ID: NoMagicNumbersID, ArgStr1: PackContext2("42", "Handle")}
	buf := make([]byte, 0, 256)

	if allocs := testing.AllocsPerRun(100, func() { buf = AppendMessage(buf[:0], &issue) }); allocs != 0 {
		t.Fatalf("AppendMessage allocated %.0f times", allocs)
	}
}

func BenchmarkAppendMessage(b *testing.B) {
	issue := Issue{ID: NoMagicNumbersID, ArgStr1: PackContext2("42", "Handle")}
	buf := make([]byte, 0, 256)

	for b.Loop() {
		buf = AppendMessage(buf[:0], &issue)
	}
}
