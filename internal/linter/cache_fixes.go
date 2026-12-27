package linter

import (
	"encoding/binary"

	"github.com/serenitysz/serenity/internal/rules"
)

// fixEncoder writes the fixes of the issues of a package. Each edit starts with a number: 0 for one
// that follows, or n for the n-th edit written before, and those linked to it. Two fixes can share
// one, such as the import that both need, which is applied once.
type fixEncoder struct {
	seen map[*rules.Edit]uint64
	buf  []byte
}

// encode returns the edits of a fix, valid until the next call.
func (f *fixEncoder) encode(fix *rules.Edit) string {
	f.buf = f.buf[:0]

	for e := fix; e != nil; e = e.Next {
		if n, ok := f.seen[e]; ok {
			f.buf = binary.AppendUvarint(f.buf, n)
			break
		}

		if f.seen == nil {
			f.seen = make(map[*rules.Edit]uint64)
		}

		f.seen[e] = uint64(len(f.seen) + 1)

		f.buf = append(f.buf, 0)
		f.buf = binary.AppendUvarint(f.buf, uint64(e.Start))
		f.buf = binary.AppendUvarint(f.buf, uint64(e.End-e.Start))
		f.buf = appendString(f.buf, e.Text)
	}

	return string(f.buf)
}

// takeFix reads what a fixEncoder writes for one fix. Without d.fixes it only skips it.
func (d *cacheDecoder) takeFix() *rules.Edit {
	size := d.takeUvarint()
	if d.err != nil || size > uint64(len(d.data)-d.off) {
		d.err = errCacheDamaged
		return nil
	}

	end := d.off + int(size)

	if !d.fixes {
		d.off = end
		return nil
	}

	var fix *rules.Edit

	for next := &fix; d.err == nil && d.off < end; next = &(*next).Next {
		if n := d.takeUvarint(); n > uint64(len(d.edits)) {
			d.err = errCacheDamaged
			break
		} else if n > 0 {
			*next = d.edits[n-1]
			break
		}

		start, length := d.takeUvarint(), d.takeUvarint()
		if start > d.size || length > d.size-start {
			d.err = errCacheDamaged
			break
		}

		*next = &rules.Edit{Start: uint32(start), End: uint32(start + length), Text: d.takeString()}
		d.edits = append(d.edits, *next)
	}

	if d.err == nil && (d.off != end || fix == nil) {
		d.err = errCacheDamaged
	}

	return fix
}
