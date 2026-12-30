package linter

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// A wordSet of any size, and indexWord, find what splitting the text into words does.
func TestWordSet(t *testing.T) {
	t.Parallel()

	words := []string{"a", "ab", "abc", "b", "bab", "x1", "_", "é", "tables", "verboseLevel", "aa", "ba"}
	parts := append([]string{" ", "\n", ".", "·", "(", "1", "Z", "a", "b", "é", "ab", "runtime·"}, words...)
	rng := rand.New(rand.NewPCG(1, 2))

	for range 10000 {
		some := words[:1+rng.IntN(len(words))]
		set := newWordSet(some)

		var src strings.Builder
		for range rng.IntN(12) {
			src.WriteString(parts[rng.IntN(len(parts))])
		}

		text := []byte(src.String())

		want := slices.DeleteFunc(slices.Clone(some), func(word string) bool { return placeOf(src.String(), word) < 0 })
		if got := set.in(text); !sameWords(got, want) {
			t.Fatalf("in %q: got %q, want %q", text, got, want)
		}

		for _, word := range some {
			if got, want := indexWord(text, []byte(word)), placeOf(src.String(), word); got != want {
				t.Fatalf("%q in %q: got %d, want %d", word, text, got, want)
			}
		}

		want = slices.DeleteFunc(slices.Clone(some), func(word string) bool { return !namesSymbol(string(text), word) })
		if got := set.inAssembly(text); !sameWords(got, want) {
			t.Fatalf("in the assembly %q: got %q, want %q", text, got, want)
		}
	}
}

// placeOf returns where a word first is in a text, not as a part of a longer one, or -1.
func placeOf(src, word string) int {
	for i := range len(src) + 1 - len(word) {
		before, after := src[:i], src[i+len(word):]
		if src[i:i+len(word)] == word && (before == "" || !isIdentByte(before[len(before)-1])) &&
			(after == "" || !isIdentByte(after[0])) {
			return i
		}
	}

	return -1
}

func sameWords(got, want []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want)))
}

func namesSymbol(src, name string) bool {
	for i := range src {
		if rest, ok := strings.CutPrefix(src[i:], "·"+name); ok && (rest == "" || !isIdentByte(rest[0])) {
			return true
		}
	}

	return false
}
