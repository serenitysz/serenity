package check

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// fixEdits returns one fix in source order without changing its chain, which other fixes
// may share. A fixed issue refers to an earlier version of the file.
func (s *sourceFiles) fixEdits(issue *rules.Issue) []*rules.Edit {
	if issue.Fix == nil || issue.WasFixed() || !issue.IsFixable() {
		return nil
	}
	s.from(issue.Path, max(1, int(issue.Line)))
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

	return s.edits
}

// position returns the one-based line and byte column, including for an insertion at EOF.
func (s *sourceFiles) position(offset uint32) (line, column int) {
	// Most edits are on the issue's line. Count from there, or from the start
	// of the file for earlier edits, such as a new import.
	line = 1
	before := s.text[:offset]
	if start := len(s.text) - len(s.rest); s.rest != "" && start <= len(before) {
		line, before = s.line, before[start:]
	}

	return line + strings.Count(before, "\n"), len(before) - strings.LastIndexByte(before, '\n')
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
