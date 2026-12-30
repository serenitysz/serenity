package linter

import (
	"math"
	"slices"
)

// wordSet finds several words in a text at once.
//
// Nearly every place is ruled out by three bytes, the one before it and its first two: each word is
// in one of eight groups, a bit, and a place can only have a word of the groups that all three
// allow.
type wordSet struct {
	words         []string
	first, second byteGroups
}

// byteGroups has the groups that allow each byte.
type byteGroups [math.MaxUint8 + 1]uint8

// wordGroups is the number of bits of a group.
const wordGroups = 8

func newWordSet(words []string) *wordSet {
	s := &wordSet{words: words}

	for i, word := range words {
		group := uint8(1) << (i % wordGroups)
		s.first[word[0]] |= group

		for c := range s.second {
			if len(word) > 1 && word[1] == byte(c) || len(word) == 1 && !isIdentByte(byte(c)) {
				s.second[c] |= group
			}
		}
	}

	return s
}

// outsideWord has every group for the bytes that a word can follow, and lastOfDot only for the last
// one of the dot that symbols of the package have in assembly.
var outsideWord, lastOfDot = func() (outside, dot byteGroups) {
	for c := range outside {
		if !isIdentByte(byte(c)) {
			outside[c] = math.MaxUint8
		}
	}

	dot[symbolDot[len(symbolDot)-1]] = math.MaxUint8

	return outside, dot
}()

const symbolDot = "·"

// fewWords is how many words take less time one by one than all at once.
const fewWords = 6

// in returns the words that src has, not as a part of a longer one.
func (s *wordSet) in(src []byte) (found []string) {
	if len(s.words) > fewWords {
		return s.find(src, &outsideWord)
	}

	for _, word := range s.words {
		if indexWord(src, []byte(word)) >= 0 {
			found = append(found, word)
		}
	}

	return found
}

// inAssembly returns the words that name a symbol of the package in assembly, such as ·name.
func (s *wordSet) inAssembly(src []byte) []string { return s.find(src, &lastOfDot) }

func (s *wordSet) find(src []byte, before *byteGroups) (found []string) {
	last, this := byte('\n'), byte('\n')

	for i, next := range src {
		if before[last]&s.first[this]&s.second[next] != 0 {
			found = s.add(found, src[i-1:])
		}

		last, this = this, next
	}

	if before[last]&s.first[this]&s.second['\n'] != 0 {
		found = s.add(found, src[len(src)-1:])
	}

	return found
}

// add adds the word that src starts with to found, if it is one of the set.
func (s *wordSet) add(found []string, src []byte) []string {
	end := 1
	for end < len(src) && isIdentByte(src[end]) {
		end++
	}

	i := slices.IndexFunc(s.words, func(word string) bool { return word == string(src[:end]) })
	if i < 0 || slices.Contains(found, s.words[i]) {
		return found
	}

	return append(found, s.words[i])
}
