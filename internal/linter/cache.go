package linter

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"unsafe"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

const (
	cacheSchemaVersion = "v6"
	cacheMagic         = "SRC5"
	cacheHashSize      = sha256.Size
	cacheSampleChunk   = 64
	cacheSampleWindows = 4
	// cacheShardChars: entries spread over directories named by their key's first hex digits.
	cacheShardChars = 2
	// Bytes an entry usually takes per input (two hashes and the stamps) and per issue.
	cacheInputSizeHint = 2*cacheHashSize + 64
	cacheIssueSizeHint = 48
)

type cacheStore struct {
	enabled    bool
	dir        string
	configHash string
	mutating   bool
}

type packageInput struct {
	Path               string
	NormalizedPath     string
	Size               int64
	ModTimeUnixNano    int64
	ChangeTimeUnixNano int64
	Device             uint64
	Inode              uint64
	FastPathSupported  bool
	Src                []byte
	Hash               [cacheHashSize]byte
	SampleHash         [cacheHashSize]byte
}

type cacheHeader struct {
	IssueCount   int
	FixableCount int
	IssueStart   int
}

// varintContinuation is the bit set in every byte of a varint but its last.
const varintContinuation = 0x80

// cacheDecoder reads a cache entry. The take methods keep the first error in err and return
// zero values after it, so a reader checks err once after a group of reads.
type cacheDecoder struct {
	data []byte
	off  int
	err  error
}

func newCacheStore(cfg *rules.LinterOptions, mutating, unsafe bool) *cacheStore {
	if cfg == nil || unsafe {
		return &cacheStore{}
	}

	perf := cfg.Performance
	if perf == nil || !perf.Use || perf.Caching == nil || !*perf.Caching {
		return &cacheStore{}
	}

	dir, err := resolveCacheDir()
	if err != nil || dir == "" {
		return &cacheStore{}
	}

	return &cacheStore{
		enabled:    true,
		dir:        dir,
		configHash: cacheConfigHash(cfg),
		mutating:   mutating,
	}
}

func resolveCacheDir() (string, error) {
	if dir := os.Getenv("SERENITY_CACHE_DIR"); dir != "" {
		return dir, nil
	}

	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(base, "serenity", "lint-cache"), nil
}

func cacheConfigHash(cfg *rules.LinterOptions) string {
	clone := *cfg
	clone.Performance = nil

	payload := struct {
		Schema  string
		Version string
		Config  rules.LinterOptions
		// Root decides which files rule exclude patterns match.
		Root string
		// Binary identifies the executable: builds without injected version flags, such as
		// go install or go build, all report the same version, yet their rules can differ.
		Binary string
	}{
		Schema:  cacheSchemaVersion,
		Version: version.Version,
		Config:  clone,
		Root:    cfg.Root,
		Binary:  binaryIdentity(),
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return cacheSchemaVersion + ":" + version.Version
	}

	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}

// executablePath finds the running binary; tests replace it.
var executablePath = os.Executable

// binaryIdentity is the running executable's size and modification time: a rebuilt or
// reinstalled binary gets a new one. It costs a readlink and a stat. Empty when unknown.
func binaryIdentity() string {
	exe, err := executablePath()
	if err != nil {
		return ""
	}

	info, err := os.Stat(exe)
	if err != nil {
		return ""
	}

	buf := strconv.AppendInt(nil, info.Size(), 10)
	buf = append(buf, ':')

	return string(strconv.AppendInt(buf, info.ModTime().UnixNano(), 10))
}

func (c *cacheStore) enabledForRun() bool {
	return c != nil && c.enabled && c.dir != ""
}

func (c *cacheStore) entryPath(inputs []packageInput) (string, error) {
	key := sha256.New()

	_, _ = key.Write([]byte(c.configHash))
	_, _ = key.Write([]byte{0})

	for _, input := range inputs {
		_, _ = key.Write([]byte(input.NormalizedPath))
		_, _ = key.Write([]byte{0})
	}

	sum := hex.EncodeToString(key.Sum(nil))
	dir := filepath.Join(c.dir, sum[:cacheShardChars])

	return filepath.Join(dir, sum+".bin"), nil
}

func (c *cacheStore) load(inputs []packageInput, limit int) ([]rules.Issue, bool) {
	data, header, ok := c.loadValidated(inputs)
	if !ok {
		return nil, false
	}

	if !c.canReuse(header) {
		return nil, false
	}

	return decodeCachedIssues(data, header, inputs, limit)
}

func (c *cacheStore) loadRaw(inputs []packageInput) (*cachedBatch, bool) {
	data, header, ok := c.loadValidated(inputs)
	if !ok {
		return nil, false
	}

	if !c.canReuse(header) {
		return nil, false
	}

	return &cachedBatch{
		data:       data,
		issueCount: header.IssueCount,
		issueStart: header.IssueStart,
		inputs:     inputs,
	}, true
}

func (c *cacheStore) canReuse(header cacheHeader) bool {
	return !c.mutating || header.FixableCount == 0
}

func (c *cacheStore) loadValidated(inputs []packageInput) ([]byte, cacheHeader, bool) {
	if !c.enabledForRun() || len(inputs) == 0 {
		return nil, cacheHeader{}, false
	}

	path, err := c.entryPath(inputs)
	if err != nil {
		return nil, cacheHeader{}, false
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, cacheHeader{}, false
	}

	header, err := validateCacheHeader(data, inputs, c.configHash)
	if err != nil {
		return nil, cacheHeader{}, false
	}

	return data, header, true
}

func (c *cacheStore) save(inputs []packageInput, issues []rules.Issue) error {
	if !c.enabledForRun() || len(inputs) == 0 {
		return nil
	}

	path, err := c.entryPath(inputs)
	if err != nil {
		return fmt.Errorf("cache key: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create cache directory: %w", err)
	}

	payload := encodeCache(inputs, issues, c.configHash)

	tmp, err := os.CreateTemp(filepath.Dir(path), "*.tmp")
	if err != nil {
		return fmt.Errorf("create cache entry: %w", err)
	}

	_, writeErr := tmp.Write(payload)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("write cache entry: %w", err)
	}

	// Renaming over the entry publishes it whole: a concurrent reader sees the old file or
	// the new one, never half of it.
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("store cache entry: %w", err)
	}

	return nil
}

func probePackageInputs(paths []string) ([]packageInput, error) {
	inputs := make([]packageInput, 0, len(paths))

	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}

		inputs = append(inputs, packageProbeFromInfo(path, info))
	}

	sort.Slice(inputs, func(i, j int) bool {
		return inputs[i].NormalizedPath < inputs[j].NormalizedPath
	})

	return inputs, nil
}

func packageProbeFromInfo(path string, info os.FileInfo) packageInput {
	stamp := readFileStamp(info)

	return packageInput{
		Path:               path,
		NormalizedPath:     normalizeIssuePath(path),
		Size:               info.Size(),
		ModTimeUnixNano:    info.ModTime().UnixNano(),
		ChangeTimeUnixNano: stamp.ChangeTimeUnixNano,
		Device:             stamp.Device,
		Inode:              stamp.Inode,
		FastPathSupported:  stamp.FastPathSupported,
	}
}

func loadPackageInputs(paths []string) ([]packageInput, error) {
	inputs, err := probePackageInputs(paths)
	if err != nil {
		return nil, err
	}

	if err := loadPackageSources(inputs); err != nil {
		return nil, err
	}

	return inputs, nil
}

func loadPackageSources(inputs []packageInput) error {
	for i := range inputs {
		if err := loadSourceIntoInput(&inputs[i]); err != nil {
			return err // @serenity-ignore error-not-wrapped: callers add the path and the error kind
		}
	}

	return nil
}

func loadSourceIntoInput(input *packageInput) error {
	if input.Src != nil {
		return nil
	}

	src, err := os.ReadFile(input.Path)
	if err != nil {
		return err // @serenity-ignore error-not-wrapped: os.ReadFile names the file; callers add the kind
	}

	input.Src = src
	input.Hash = sha256.Sum256(src)
	input.SampleHash = sampleHashFromBytes(src)

	return nil
}

func matchesFastPath(input packageInput, cached packageInput) bool {
	return input.Size == cached.Size &&
		input.ModTimeUnixNano == cached.ModTimeUnixNano &&
		input.ChangeTimeUnixNano == cached.ChangeTimeUnixNano &&
		input.Device == cached.Device &&
		input.Inode == cached.Inode
}

func encodeCache(inputs []packageInput, issues []rules.Issue, configHash string) []byte {
	buf := make([]byte, 0, estimateCacheSize(inputs, issues, configHash))
	pathIndex := make(map[string]uint64, len(inputs))

	buf = append(buf, cacheMagic...)
	buf = appendString(buf, configHash)
	buf = appendUvarint(buf, uint64(len(inputs)))

	for i, input := range inputs {
		pathIndex[input.NormalizedPath] = uint64(i + 1)
		buf = appendString(buf, input.NormalizedPath)
		buf = appendVarint(buf, input.Size)
		buf = appendVarint(buf, input.ModTimeUnixNano)
		buf = appendVarint(buf, input.ChangeTimeUnixNano)
		buf = appendUvarint(buf, input.Device)
		buf = appendUvarint(buf, input.Inode)
		buf = append(buf, input.Hash[:]...)
		buf = append(buf, input.SampleHash[:]...)
	}

	buf = appendUvarint(buf, uint64(len(issues)))
	buf = appendUvarint(buf, uint64(countFixableIssues(issues)))

	for _, issue := range issues {
		normalizedPath := normalizeIssuePath(issue.Filename())
		ref := pathIndex[normalizedPath]

		buf = appendUvarint(buf, ref)
		if ref == 0 {
			buf = appendString(buf, normalizedPath)
		}

		buf = appendUvarint(buf, uint64(issue.Line))
		buf = appendUvarint(buf, uint64(issue.Column))
		buf = appendUvarint(buf, uint64(issue.ID))
		buf = append(buf, issue.Flags, byte(issue.Severity))
		buf = appendUvarint(buf, uint64(issue.ArgInt1))
		buf = appendUvarint(buf, uint64(issue.ArgInt2))
		buf = appendString(buf, issue.ArgStr1)
	}

	return buf
}

func validateCacheHeader(data []byte, inputs []packageInput, configHash string) (cacheHeader, error) {
	dec := cacheDecoder{data: data}

	if string(dec.takeBytes(len(cacheMagic))) != cacheMagic {
		return cacheHeader{}, errors.New("invalid cache magic")
	}

	if dec.takeString() != configHash {
		return cacheHeader{}, errors.New("stale cache config")
	}

	if int(dec.takeUvarint()) != len(inputs) || dec.err != nil {
		return cacheHeader{}, errors.New("unexpected cache file count")
	}

	for i := range inputs {
		cached := dec.takeInput()
		if dec.err != nil {
			return cacheHeader{}, dec.err
		}

		if err := checkCachedInput(&inputs[i], &cached); err != nil {
			return cacheHeader{}, err
		}
	}

	header := cacheHeader{
		IssueCount:   int(dec.takeUvarint()),
		FixableCount: int(dec.takeUvarint()),
		IssueStart:   dec.off,
	}

	return header, dec.err
}

// takeInput reads the path and stamps of one source file, in the order appendCacheEntry
// writes them.
func (d *cacheDecoder) takeInput() packageInput {
	return packageInput{
		NormalizedPath:     d.takeString(),
		Size:               d.takeVarint(),
		ModTimeUnixNano:    d.takeVarint(),
		ChangeTimeUnixNano: d.takeVarint(),
		Device:             d.takeUvarint(),
		Inode:              d.takeUvarint(),
		Hash:               d.takeHash(),
		SampleHash:         d.takeHash(),
	}
}

// checkCachedInput reports whether a cache entry still describes input. Unchanged stamps
// and sampled bytes are trusted; otherwise the whole file is read and hashed.
func checkCachedInput(input, cached *packageInput) error {
	if cached.NormalizedPath != input.NormalizedPath {
		return errors.New("unexpected cache path")
	}

	if input.FastPathSupported && matchesFastPath(*input, *cached) {
		currentSampleHash, err := readSampleHash(input.Path, input.Size)
		if err == nil && currentSampleHash == cached.SampleHash {
			return nil
		}
	}

	if err := loadSourceIntoInput(input); err != nil {
		return fmt.Errorf("check cached file: %w", err)
	}

	if input.Hash != cached.Hash {
		return errors.New("stale cache content")
	}

	return nil
}

func decodeCachedIssues(data []byte, header cacheHeader, inputs []packageInput, limit int) ([]rules.Issue, bool) {
	dec := cacheDecoder{data: data, off: header.IssueStart}
	target := header.IssueCount
	if limit > 0 && limit < target {
		target = limit
	}
	issues := make([]rules.Issue, target)

	// Every issue is decoded, even past the limit, so a damaged entry is never trusted.
	var skipped rules.Issue

	for i := range header.IssueCount {
		dst := &skipped
		if i < target {
			dst = &issues[i]
		}

		dec.takeIssue(inputs, dst)

		if dec.err != nil {
			return nil, false
		}
	}

	return issues, true
}

func decodeCachedIssuesInto(dst []rules.Issue, batch *cachedBatch) (int, bool) {
	if batch == nil {
		return 0, true
	}

	dec := cacheDecoder{data: batch.data, off: batch.issueStart}
	count := 0

	for range batch.issueCount {
		dec.takeIssue(batch.inputs, &dst[count])
		if dec.err != nil {
			return count, false
		}

		count++
	}

	return count, true
}

// takeIssue reads one issue into issue, every field of which it sets. Its path is either a
// reference to one of inputs, counted from 1, or written out in full.
func (d *cacheDecoder) takeIssue(inputs []packageInput, issue *rules.Issue) {
	if ref := d.takeUvarint(); ref > 0 {
		if ref > uint64(len(inputs)) {
			d.fail(errors.New("invalid cache path reference"))

			return
		}

		issue.Path = inputs[ref-1].Path
	} else {
		issue.Path = d.takeString()
	}

	issue.Line = uint32(d.takeUvarint())
	issue.Column = uint32(d.takeUvarint())
	issue.ID = uint16(d.takeUvarint())
	issue.Flags = d.takeByte()
	issue.Severity = rules.Severity(d.takeByte())
	issue.ArgInt1 = uint32(d.takeUvarint())
	issue.ArgInt2 = uint32(d.takeUvarint())
	issue.ArgStr1 = d.takeString()
}

func estimateCacheSize(inputs []packageInput, issues []rules.Issue, configHash string) int {
	size := len(cacheMagic) + len(configHash) + len(inputs)*cacheInputSizeHint + len(issues)*cacheIssueSizeHint

	for _, input := range inputs {
		size += len(input.NormalizedPath)
	}

	for _, issue := range issues {
		size += len(issue.ArgStr1)
	}

	return size
}

func countFixableIssues(issues []rules.Issue) int {
	count := 0

	for _, issue := range issues {
		if issue.IsFixable() {
			count++
		}
	}

	return count
}

func normalizeIssuePath(path string) string {
	if path == "" {
		return ""
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}

	return abs
}

func truncateIssues(issues []rules.Issue, max int) []rules.Issue {
	if max <= 0 {
		return issues[:0]
	}

	if len(issues) <= max {
		return issues
	}

	return issues[:max]
}

func appendUvarint(dst []byte, value uint64) []byte {
	var buf [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(buf[:], value)
	return append(dst, buf[:n]...)
}

func appendVarint(dst []byte, value int64) []byte {
	var buf [binary.MaxVarintLen64]byte
	n := binary.PutVarint(buf[:], value)
	return append(dst, buf[:n]...)
}

func appendString(dst []byte, value string) []byte {
	dst = appendUvarint(dst, uint64(len(value)))
	return append(dst, value...)
}

func (d *cacheDecoder) fail(err error) {
	if d.err == nil {
		d.err = err
	}
}

func (d *cacheDecoder) takeUvarint() uint64 {
	if d.err != nil {
		return 0
	}

	// Most values (columns, rule ids, small counts) fit in the first byte.
	if d.off < len(d.data) && d.data[d.off] < varintContinuation {
		v := uint64(d.data[d.off])
		d.off++

		return v
	}

	v, err := d.readUvarint()
	if err != nil {
		d.err = err
	}

	return v
}

func (d *cacheDecoder) takeVarint() int64 {
	if d.err != nil {
		return 0
	}

	v, err := d.readVarint()
	if err != nil {
		d.err = err
	}

	return v
}

func (d *cacheDecoder) takeString() string {
	if d.err != nil {
		return ""
	}

	v, err := d.readString()
	if err != nil {
		d.err = err
	}

	return v
}

func (d *cacheDecoder) takeBytes(length int) []byte {
	if d.err != nil {
		return nil
	}

	v, err := d.readBytes(length)
	if err != nil {
		d.err = err
	}

	return v
}

func (d *cacheDecoder) takeByte() byte {
	if d.err != nil {
		return 0
	}

	v, err := d.readByte()
	if err != nil {
		d.err = err
	}

	return v
}

func (d *cacheDecoder) takeHash() [cacheHashSize]byte {
	if d.err != nil {
		return [cacheHashSize]byte{}
	}

	v, err := d.readHash()
	if err != nil {
		d.err = err
	}

	return v
}

func (d *cacheDecoder) readUvarint() (uint64, error) {
	if d.off >= len(d.data) {
		return 0, errors.New("unexpected end of cache")
	}

	value, n := binary.Uvarint(d.data[d.off:])
	if n <= 0 {
		return 0, errors.New("invalid cache uvarint")
	}

	d.off += n

	return value, nil
}

func (d *cacheDecoder) readVarint() (int64, error) {
	if d.off >= len(d.data) {
		return 0, errors.New("unexpected end of cache")
	}

	value, n := binary.Varint(d.data[d.off:])
	if n <= 0 {
		return 0, errors.New("invalid cache varint")
	}

	d.off += n

	return value, nil
}

func (d *cacheDecoder) readString() (string, error) {
	length, err := d.readUvarint()
	if err != nil {
		return "", err
	}

	bytes, err := d.readBytes(int(length))
	if err != nil {
		return "", err
	}

	if len(bytes) == 0 {
		return "", nil
	}

	return unsafe.String(unsafe.SliceData(bytes), len(bytes)), nil
}

func (d *cacheDecoder) readBytes(length int) ([]byte, error) {
	if length < 0 || d.off+length > len(d.data) {
		return nil, errors.New("unexpected end of cache")
	}

	bytes := d.data[d.off : d.off+length]
	d.off += length

	return bytes, nil
}

func (d *cacheDecoder) readByte() (byte, error) {
	if d.off >= len(d.data) {
		return 0, errors.New("unexpected end of cache")
	}

	value := d.data[d.off]
	d.off++

	return value, nil
}

func (d *cacheDecoder) readHash() ([cacheHashSize]byte, error) {
	var hash [cacheHashSize]byte

	bytes, err := d.readBytes(cacheHashSize)
	if err != nil {
		return hash, err
	}

	copy(hash[:], bytes)

	return hash, nil
}

func sampleHashFromBytes(src []byte) [cacheHashSize]byte {
	if len(src) <= cacheSampleChunk*cacheSampleWindows {
		return sha256.Sum256(src)
	}

	hash := sha256.New()

	for _, window := range sampleWindows(int64(len(src))) {
		if window.end <= window.start {
			continue
		}

		_, _ = hash.Write(src[window.start:window.end])
	}

	return sliceHashToArray(hash.Sum(nil))
}

func readSampleHash(path string, size int64) ([cacheHashSize]byte, error) {
	if size <= cacheSampleChunk*cacheSampleWindows {
		file, err := os.Open(path)
		if err != nil {
			return [cacheHashSize]byte{}, err
		}
		defer file.Close()

		var buffer [cacheSampleChunk * cacheSampleWindows]byte
		n, err := file.Read(buffer[:])
		if err != nil && !errors.Is(err, io.EOF) {
			return [cacheHashSize]byte{}, err
		}

		return sha256.Sum256(buffer[:n]), nil
	}

	file, err := os.Open(path)
	if err != nil {
		return [cacheHashSize]byte{}, err
	}
	defer file.Close()

	hash := sha256.New()
	var buffer [cacheSampleChunk]byte

	for _, window := range sampleWindows(size) {
		if window.end <= window.start {
			continue
		}

		length := window.end - window.start
		n, err := file.ReadAt(buffer[:length], int64(window.start))
		if err != nil && !errors.Is(err, io.EOF) {
			return [cacheHashSize]byte{}, err
		}

		_, _ = hash.Write(buffer[:n])
	}

	return sliceHashToArray(hash.Sum(nil)), nil
}

type sampleWindow struct {
	start int
	end   int
}

func sampleWindows(size int64) []sampleWindow {
	if size <= cacheSampleChunk*cacheSampleWindows {
		return []sampleWindow{{start: 0, end: int(size)}}
	}

	// The windows start at 0, 1/3 and 2/3 of the file, and the last one ends with it.
	var offsets [cacheSampleWindows]int64
	for i := range cacheSampleWindows - 1 {
		offsets[i] = size * int64(i) / (cacheSampleWindows - 1)
	}
	offsets[cacheSampleWindows-1] = size - cacheSampleChunk
	windows := make([]sampleWindow, 0, cacheSampleWindows)
	lastEnd := -1

	for _, offset := range offsets {
		if offset < 0 {
			offset = 0
		}
		if offset > size-cacheSampleChunk {
			offset = size - cacheSampleChunk
		}

		start := int(offset)
		if start < lastEnd {
			start = lastEnd
		}

		end := start + cacheSampleChunk
		if end > int(size) {
			end = int(size)
		}
		if start >= end {
			continue
		}

		windows = append(windows, sampleWindow{start: start, end: end})
		lastEnd = end
	}

	return windows
}

func sliceHashToArray(sum []byte) [cacheHashSize]byte {
	var hash [cacheHashSize]byte
	copy(hash[:], sum)
	return hash
}
