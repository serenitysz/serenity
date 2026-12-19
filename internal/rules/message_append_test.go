package rules

import (
	"math"
	"testing"
)

func TestAppendMessageMatchesReference(t *testing.T) {
	t.Parallel()

	sep := messageContextSeparator
	strs := []string{
		"", "x", "Name", "a" + sep + "b", sep + "b", "a" + sep, "a" + sep + "b" + sep + "c",
		`quote " and \ backslash`, "ação ✓ 😀", "tab\tnew\nline\x00", "bad \xff utf8",
		"func" + sep + "[]map[string]int",
	}
	ints := []uint32{0, 1, 2, 3, 7, 42, math.MaxUint32}

	checked := 0

	for id := 0; id <= RuleIDLimit()+2; id++ {
		for _, s := range strs {
			for _, i1 := range ints {
				for _, i2 := range ints {
					issue := Issue{ID: uint16(id), ArgStr1: s, ArgInt1: i1, ArgInt2: i2}

					want := refFormatMessage(issue)
					got := string(AppendMessage(nil, &issue))

					if got != want {
						t.Fatalf("id %d, arg %q, ints %d/%d:\n got  %q\n want %q", id, s, i1, i2, got, want)
					}

					if FormatMessage(issue) != want {
						t.Fatalf("FormatMessage differs for id %d arg %q", id, s)
					}

					checked++
				}
			}
		}
	}

	if checked == 0 {
		t.Fatal("no cases checked")
	}
}

func TestAppendMessageDoesNotAllocateWithRoom(t *testing.T) {
	issue := Issue{ID: NoMagicNumbersID, ArgStr1: "42" + messageContextSeparator + "Handle"}
	buf := make([]byte, 0, 256)

	allocs := testing.AllocsPerRun(100, func() {
		buf = AppendMessage(buf[:0], &issue)
	})

	if allocs != 0 {
		t.Fatalf("AppendMessage allocated %.0f times", allocs)
	}
}

func BenchmarkFormatMessageReference(b *testing.B) {
	issue := Issue{ID: NoMagicNumbersID, ArgStr1: "42" + messageContextSeparator + "Handle"}

	for b.Loop() {
		_ = refFormatMessage(issue)
	}
}

func BenchmarkAppendMessage(b *testing.B) {
	issue := Issue{ID: NoMagicNumbersID, ArgStr1: "42" + messageContextSeparator + "Handle"}
	buf := make([]byte, 0, 256)

	for b.Loop() {
		buf = AppendMessage(buf[:0], &issue)
	}
}
