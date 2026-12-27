package linter

import (
	"encoding/binary"

	"github.com/serenitysz/serenity/internal/rules"
)

// editEncoder writes the fixes of a package, and has the number of each edit written. Two fixes can
// share one, such as the import that both need, which is applied once.
type editEncoder map[*rules.Edit]uint64

// What starts an edit. A larger number says that the fix goes on as it did from an edit written
// before: its number, counting from firstShared.
const (
	endOfFix = iota
	newEdit
	firstShared
)

func (e editEncoder) append(buf []byte, fix *rules.Edit) []byte {
	for ; fix != nil; fix = fix.Next {
		if n, ok := e[fix]; ok {
			return binary.AppendUvarint(buf, firstShared+n)
		}

		e[fix] = uint64(len(e))

		buf = append(buf, newEdit)
		buf = binary.AppendUvarint(buf, uint64(fix.Start))
		buf = binary.AppendUvarint(buf, uint64(fix.End-fix.Start))
		buf = appendString(buf, fix.Text)
	}

	return append(buf, endOfFix)
}

// takeFix reads what an editEncoder writes for one fix.
func (d *cacheDecoder) takeFix() (fix *rules.Edit) {
	for next := &fix; ; next = &(*next).Next {
		start := d.takeUvarint()

		switch {
		case d.err != nil || start == endOfFix:
			return fix
		case start >= firstShared:
			if start -= firstShared; start >= uint64(len(d.edits)) {
				d.err = errCacheDamaged
				return nil
			}

			*next = d.edits[start]

			return fix
		}

		from, length := d.takeUvarint(), d.takeUvarint()
		if from > d.size || length > d.size-from {
			d.err = errCacheDamaged
			return nil
		}

		*next = &rules.Edit{Start: uint32(from), End: uint32(from + length), Text: d.takeString()}
		d.edits = append(d.edits, *next)
	}
}
