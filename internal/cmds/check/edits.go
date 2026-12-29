package check

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/serenitysz/serenity/internal/rules"
)

// fixEdits returns one fix in source order without changing its chain, which other fixes
// may share. A fixed issue refers to an earlier version of the file.
func (s *sourceFiles) fixEdits(issue *rules.Issue) []*rules.Edit {
	if issue.Fix == nil || issue.WasFixed() || !issue.IsFixable() {
		return nil
	}
	if issue.Path != s.path {
		s.open(issue.Path)
	}
	if s.text == "" {
		return nil
	}

	s.edits = s.edits[:0]
	for e := issue.Fix; e != nil; e = e.Next {
		if e.Start > e.End || uint64(e.End) > uint64(len(s.text)) {
			return nil
		}
		s.edits = append(s.edits, e)
	}
	slices.SortStableFunc(s.edits, func(a, b *rules.Edit) int { return cmp.Compare(a.Start, b.Start) })
	for i := 1; i < len(s.edits); i++ {
		if s.edits[i].Start < s.edits[i-1].End {
			return nil
		}
	}

	if s.starts == nil {
		s.starts = []int{0}
		for i := range len(s.text) {
			if s.text[i] == '\n' {
				s.starts = append(s.starts, i+1)
			}
		}
	}

	return s.edits
}

// position returns the one-based line and byte column, including for an insertion at EOF.
func (s *sourceFiles) position(offset uint32) (line, column int) {
	line, exact := slices.BinarySearch(s.starts, int(offset))
	if exact {
		line++
	}

	return line, int(offset) - s.starts[line-1] + 1
}

func (s *sourceFiles) appendPosition(buf []byte, offset uint32) []byte {
	line, column := s.position(offset)
	buf = append(buf, `{"line":`...)
	buf = strconv.AppendInt(buf, int64(line), 10)
	buf = appendJSONIntField(buf, "column", column)
	buf = appendJSONIntField(buf, "offset", int(offset))

	return append(buf, '}')
}

func (s *sourceFiles) appendEdits(buf []byte, edits []*rules.Edit) []byte {
	buf = append(buf, `,"edits":[`...)
	for i, e := range edits {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = append(buf, `{"start":`...)
		buf = s.appendPosition(buf, e.Start)
		buf = append(buf, `,"end":`...)
		buf = s.appendPosition(buf, e.End)
		buf = append(buf, `,"text":`...)
		buf = appendJSONString(buf, e.Text)
		buf = append(buf, '}')
	}

	return append(buf, ']')
}

func (s *sarifResults) appendFix(buf []byte, edits []*rules.Edit) []byte {
	buf = append(buf, `,"fixes":[{"artifactChanges":[{"artifactLocation":`...)
	buf = append(buf, s.uri...)
	buf = append(buf, `,"replacements":[`...)
	for i, e := range edits {
		if i > 0 {
			buf = append(buf, ',')
		}

		line, start := s.cols.sources.position(e.Start)
		last, end := s.cols.sources.position(e.End)
		buf = append(buf, `{"deletedRegion":{"startLine":`...)
		buf = strconv.AppendInt(buf, int64(line), 10)
		buf = appendJSONIntField(buf, "startColumn", s.cols.convert(s.uriFor, line, start))
		buf = appendJSONIntField(buf, "endLine", last)
		buf = appendJSONIntField(buf, "endColumn", s.cols.convert(s.uriFor, last, end))
		buf = append(buf, `},"insertedContent":{"text":`...)
		buf = appendJSONString(buf, e.Text)
		buf = append(buf, '}', '}')
	}

	return append(buf, `]}]}]`...)
}
