package rules

import (
	"bytes"
	"go/token"
)

// Edit replaces the bytes of a file from Start to End with Text. A fix is one or more of them,
// linked, that only make sense together.
type Edit struct {
	Text       string
	Start, End uint32
	Next       *Edit
}

// Then returns the fix with the edits of e and then those of next. Without one of them, there is
// no fix.
func (e *Edit) Then(next *Edit) *Edit {
	if e == nil || next == nil {
		return nil
	}

	last := e
	for last.Next != nil {
		last = last.Next
	}

	last.Next = next

	return e
}

// Touches reports whether e and other change the same bytes, or whether the order in which they
// are applied would show: one of them only inserts, right where the other one is.
func (e *Edit) Touches(other *Edit) bool {
	if e.Start == e.End || other.Start == other.End {
		return e.Start <= other.End && other.Start <= e.End
	}

	return e.Start < other.End && other.Start < e.End
}

// ApplyEdits returns src with the edits, which are in the order of their offsets and do not touch
// each other, unless they are of the same fix.
func ApplyEdits(src []byte, edits []*Edit) []byte {
	size := len(src)
	for _, e := range edits {
		size += len(e.Text) - int(e.End-e.Start)
	}

	out := make([]byte, 0, size)
	at := uint32(0)

	for _, e := range edits {
		out = append(append(out, src[at:e.Start]...), e.Text...)
		at = e.End
	}

	return append(out, src[at:]...)
}

// Replace returns the edit of the text between two positions, or nil when that would drop a
// comment: nothing tells where it belongs after the fix.
func (r *Runner) Replace(from, to token.Pos, text string) *Edit {
	if HasComment(r.Text(from, to)) {
		return nil
	}

	return &Edit{Text: text, Start: r.Offset(from), End: r.Offset(to)}
}

// Text returns the source between two positions.
func (r *Runner) Text(from, to token.Pos) []byte {
	return r.Src[r.Offset(from):r.Offset(to)]
}

// Offset returns the offset of a position in the source.
func (r *Runner) Offset(pos token.Pos) uint32 { return uint32(pos - r.File.FileStart) }

// HasComment reports whether src may have a comment. It also finds the marks in a string.
func HasComment(src []byte) bool {
	return bytes.Contains(src, []byte("//")) || bytes.Contains(src, []byte("/*"))
}
