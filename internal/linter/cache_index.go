package linter

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"

	"github.com/serenitysz/serenity/internal/readfile"
)

const (
	// cacheMagic starts every index, and tells the ones that another version wrote.
	cacheMagic = "serenity cache " + cacheSchemaVersion + "\n"
	// An indexHeader follows the magic: three little-endian numbers of 8 bytes, at these offsets.
	packagesAt      = len(cacheMagic)
	headAt          = packagesAt + 8
	bodiesAt        = headAt + 8
	indexHeaderSize = bodiesAt + 8
	// minKeySize is the least a package takes in the head: the sizes of its key and its body.
	minKeySize = 2
)

// indexHeader starts an index file. It has a fixed size, so that serenity cache can describe an
// index, and find its keys, without reading all of it.
//
// The build follows, then the key and the size of the body of each package, sorted by key, and
// then the bodies in the same order.
type indexHeader struct {
	packages int
	head     int64 // the size of what comes before the bodies, the header included
	bodies   int64
}

// parseIndexHeader reads the header at the start of data. ok is false unless it describes a file
// of size bytes, so a file cut short, damaged or of another version is told by its header.
func parseIndexHeader(data []byte, size int64) (header indexHeader, ok bool) {
	if len(data) < indexHeaderSize || string(data[:len(cacheMagic)]) != cacheMagic {
		return header, false
	}

	packages := binary.LittleEndian.Uint64(data[packagesAt:])
	head := binary.LittleEndian.Uint64(data[headAt:])
	bodies := binary.LittleEndian.Uint64(data[bodiesAt:])

	total := uint64(size)
	if head < uint64(indexHeaderSize) || head > total || bodies != total-head || packages > head/minKeySize {
		return header, false
	}

	return indexHeader{packages: int(packages), head: int64(head), bodies: int64(bodies)}, true
}

// put writes the header over the start of head.
func (h indexHeader) put(head []byte) {
	copy(head, cacheMagic)
	binary.LittleEndian.PutUint64(head[packagesAt:], uint64(h.packages))
	binary.LittleEndian.PutUint64(head[headAt:], uint64(h.head))
	binary.LittleEndian.PutUint64(head[bodiesAt:], uint64(h.bodies))
}

// indexKeys reads the head of an index, and tells a damaged one.
type indexKeys struct {
	dec  cacheDecoder
	left uint64 // the size of the bodies that no key read so far has
	last string
}

// readKeys starts reading head, which the keys returned alias.
func (h indexHeader) readKeys(head []byte) (keys indexKeys, build string) {
	keys = indexKeys{dec: cacheDecoder{data: head, off: indexHeaderSize}, left: uint64(h.bodies)}

	return keys, keys.dec.takeString()
}

// next returns the key of the next package and the size of its body. ok is false when the index
// is damaged. A run finds a key by binary search, so they must be in order.
func (k *indexKeys) next() (key string, size int64, ok bool) {
	key = k.dec.takeString()
	n := k.dec.takeUvarint()

	if k.dec.err != nil || n > k.left || key <= k.last {
		return "", 0, false
	}

	k.left -= n
	k.last = key

	return key, int64(n), true
}

// done reports whether the keys read were all there is.
func (k *indexKeys) done() bool {
	return k.dec.err == nil && k.dec.off == len(k.dec.data) && k.left == 0
}

// readCacheIndex reads the index at path. The entries alias the bytes of the file. ok is false
// when it is missing, damaged or in the format of another version.
func readCacheIndex(path string) (build string, entries []cacheEntry, ok bool) {
	data, err := readfile.Into(nil, path)
	if err != nil {
		return "", nil, false
	}

	header, ok := parseIndexHeader(data, int64(len(data)))
	if !ok {
		return "", nil, false
	}

	keys, build := header.readKeys(data[:header.head])
	bodies := data[header.head:]
	entries = make([]cacheEntry, header.packages)

	for i := range entries {
		key, size, ok := keys.next()
		if !ok {
			return "", nil, false
		}

		entries[i] = cacheEntry{key: key, body: bodies[:size:size]}
		bodies = bodies[size:]
	}

	return build, entries, keys.done()
}

// writeCacheIndex replaces the index at path. entries are sorted by key.
func writeCacheIndex(path, build string, entries []cacheEntry) error {
	header := indexHeader{packages: len(entries)}

	size := indexHeaderSize + stringSize(build)
	for i := range entries {
		size += stringSize(entries[i].key) + uvarintSize(len(entries[i].body))
		header.bodies += int64(len(entries[i].body))
	}

	header.head = int64(size)

	head := make([]byte, indexHeaderSize, size)
	header.put(head)
	head = appendString(head, build)

	for i := range entries {
		head = appendString(head, entries[i].key)
		head = binary.AppendUvarint(head, uint64(len(entries[i].body)))
	}

	return replaceIndex(path, func(file *os.File) error {
		// Joins small bodies into large writes. A small index is written whole.
		out := bufio.NewWriterSize(file, int(min(header.head+header.bodies, cacheWriteBuffer)))
		_, _ = out.Write(head) // Flush returns the first error

		for i := range entries {
			_, _ = out.Write(entries[i].body)
		}

		return out.Flush()
	})
}

// replaceIndex replaces the index at path with what write puts in the file it gets.
func replaceIndex(path string, write func(*os.File) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create cache directory: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*"+cacheTempExt)
	if err != nil {
		return fmt.Errorf("create cache index: %w", err)
	}

	err = errors.Join(write(tmp), tmp.Close())

	// Renaming over the index publishes it whole: a concurrent reader sees the old file or the
	// new one, never half of it. Of two runs that end together, the last one wins.
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}

	if err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("write cache index: %w", err)
	}

	return nil
}

// stringSize is how many bytes appendString adds for value.
func stringSize(value string) int { return uvarintSize(len(value)) + len(value) }

// uvarintSize is how many bytes binary.AppendUvarint adds for n, which has 7 bits in each.
func uvarintSize(n int) int {
	const bitsPerByte = 7

	return (bits.Len(uint(n)|1) + bitsPerByte - 1) / bitsPerByte
}
