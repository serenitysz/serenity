package linter

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// A wordSet finds what looking for each word alone does.
func TestWordSet(t *testing.T) {
	t.Parallel()

	words := []string{"a", "ab", "abc", "b", "bab", "x1", "_", "é", "tables", "verboseLevel", "aa", "ba"}
	parts := append([]string{" ", "\n", ".", "·", "(", "1", "Z", "a", "b", "é", "ab", "runtime·"}, words...)
	rng := rand.New(rand.NewPCG(1, 2))
	set := newWordSet(words)

	for range 3000 {
		var src strings.Builder
		for range rng.IntN(12) {
			src.WriteString(parts[rng.IntN(len(parts))])
		}

		text := []byte(src.String())

		want := slices.DeleteFunc(slices.Clone(words), func(word string) bool { return indexWord(text, []byte(word)) < 0 })
		if got := set.in(text); !sameWords(got, want) {
			t.Fatalf("in %q: got %q, want %q", text, got, want)
		}

		want = slices.DeleteFunc(slices.Clone(words), func(word string) bool { return !namesSymbol(string(text), word) })
		if got := set.inAssembly(text); !sameWords(got, want) {
			t.Fatalf("in the assembly %q: got %q, want %q", text, got, want)
		}
	}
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
