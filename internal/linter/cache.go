package linter

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

const (
	// v11: entries have the files next to the package that its issues depend on.
	cacheSchemaVersion = "v11"
	// cacheMagic starts every index, and tells the ones that another version wrote.
	cacheMagic    = "serenity cache " + cacheSchemaVersion + "\n"
	cacheHashSize = sha256.Size
	// racyWindow is how long before a run a file must have last changed for the run to store
	// its stamps, like git's racy index entries: another change within the same clock tick
	// would leave them equal. It covers file systems that count in whole seconds.
	racyWindow = 2 * time.Second
	// Bytes an entry usually takes per input (a hash and the stamps) and per issue.
	cacheInputSizeHint = cacheHashSize + 64
	cacheIssueSizeHint = 24
	// cacheWriteBuffer joins the entries of small packages into large writes.
	cacheWriteBuffer = 256 << 10
)

// cacheStore keeps the issues of every package of a project in one index file, read whole when
// a run starts and replaced when it ends, if a package changed.
//
// The file is the magic, which has the version of the format, the build, the number of entries,
// their keys and sizes, sorted by key, and then the entries themselves in the same order.
type cacheStore struct {
	enabled bool
	// path names the index after the project and its config, so configs do not evict each other.
	path string
	// build identifies the executable. Another one may have other rules, so it starts over.
	build    string
	mutating bool
	// settledBefore: the stamps of files changed since, in Unix nanoseconds, are not stored.
	settledBefore int64

	entries []cacheEntry // sorted by key; they alias the file's bytes

	mu    sync.Mutex
	saved []cacheEntry // what this run adds or replaces
}

// cacheEntry holds the encoded files and issues of one job. The key is the package's directory,
// or the file when it is linted alone, which can give other issues than linting its package.
type cacheEntry struct {
	key  string
	body []byte
}

type packageInput struct {
	Path               string
	Size               int64
	ModTimeUnixNano    int64
	ChangeTimeUnixNano int64
	Device             uint64
	Inode              uint64
	FastPathSupported  bool
	Src                []byte
	Hash               [cacheHashSize]byte
	Issues             int // how many the cache holds for the file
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
		enabled:  true,
		path:     filepath.Join(dir, cacheConfigHash(cfg)+cacheIndexExt),
		build:    version.Version + ":" + binaryIdentity(),
		mutating: mutating,

		settledBefore: time.Now().Add(-racyWindow).UnixNano(),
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

	// Root decides which files rule exclude patterns match. Without a config there is none, and
	// the working directory stands for the project.
	root := cfg.Root
	if root == "" {
		root, _ = os.Getwd()
	}

	data, err := json.Marshal(struct {
		Schema string
		Config rules.LinterOptions
		Root   string
	}{cacheSchemaVersion, clone, root})
	if err != nil {
		data = []byte(cacheSchemaVersion + root)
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
	return c != nil && c.enabled
}

// open reads the index. A missing, damaged or outdated one leaves the cache empty.
func (c *cacheStore) open() {
	if !c.enabledForRun() {
		return
	}

	c.entries, c.saved = nil, nil

	if index, outdated, err := readCacheIndex(c.path); err == nil && !outdated && index.build == c.build {
		c.entries = index.entries
	}
}

// cacheIndex is the content of an index file.
type cacheIndex struct {
	build   string
	entries []cacheEntry // sorted by key; they alias the file's bytes
}

// readCacheIndex reads the index at path. outdated is set when the file is damaged, or in the
// format of another version.
func readCacheIndex(path string) (index cacheIndex, outdated bool, err error) {
	data, err := readfile.Into(nil, path)
	if err != nil {
		return index, false, err
	}

	dec := cacheDecoder{data: data}
	if string(dec.takeBytes(len(cacheMagic))) != cacheMagic {
		return index, true, nil
	}

	build := dec.takeString()

	count := dec.takeUvarint()
	if count > uint64(len(data)) {
		return index, true, nil
	}

	entries := make([]cacheEntry, count)
	sizes := make([]int, count)

	for i := range entries {
		entries[i].key = dec.takeString()
		sizes[i] = int(dec.takeUvarint())
	}

	for i := range entries {
		entries[i].body = dec.takeBytes(sizes[i])
	}

	if dec.err != nil || dec.off != len(data) {
		return index, true, nil
	}

	return cacheIndex{build: build, entries: entries}, false, nil
}

// filled reports whether the index held any entry.
func (c *cacheStore) filled() bool {
	return c != nil && len(c.entries) > 0
}

// close replaces the index when this run saved an entry. Entries it did not touch stay, unless
// what they describe is gone.
func (c *cacheStore) close() error {
	if !c.enabledForRun() || len(c.saved) == 0 {
		return nil
	}

	byKey := func(a, b cacheEntry) int { return strings.Compare(a.key, b.key) }
	slices.SortFunc(c.saved, byKey)

	all := c.saved
	for _, entry := range c.entries {
		if _, replaced := slices.BinarySearchFunc(c.saved, entry, byKey); replaced {
			continue
		}

		if _, err := os.Lstat(entry.key); err == nil {
			all = append(all, entry)
		}
	}

	slices.SortFunc(all, byKey)

	index := cacheIndex{build: c.build, entries: all}

	return index.write(c.path)
}

// head encodes what comes before the entries in the file.
func (x *cacheIndex) head() []byte {
	head := appendString([]byte(cacheMagic), x.build)
	head = binary.AppendUvarint(head, uint64(len(x.entries)))

	for _, entry := range x.entries {
		head = appendString(head, entry.key)
		head = binary.AppendUvarint(head, uint64(len(entry.body)))
	}

	return head
}

// write replaces the index file at path.
func (x *cacheIndex) write(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create cache directory: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*"+cacheTempExt)
	if err != nil {
		return fmt.Errorf("create cache index: %w", err)
	}

	out := bufio.NewWriterSize(tmp, cacheWriteBuffer)
	_, _ = out.Write(x.head()) // Flush returns the first error

	for _, entry := range x.entries {
		_, _ = out.Write(entry.body)
	}

	err = errors.Join(out.Flush(), tmp.Close())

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

// load appends the stored issues of key to dst when its files are still the ones in inputs.
func (c *cacheStore) load(key string, inputs []packageInput, dst []rules.Issue) ([]rules.Issue, bool) {
	i, found := slices.BinarySearchFunc(c.entries, key, func(e cacheEntry, key string) int {
		return strings.Compare(e.key, key)
	})
	if !found {
		return dst, false
	}

	dec := cacheDecoder{data: c.entries[i].body}
	fixable := dec.takeUvarint()

	if dec.takeUvarint() != uint64(len(inputs)) || (c.mutating && fixable > 0) {
		return dst, false
	}

	for i := range inputs {
		cached := dec.takeInput()
		if dec.err != nil || !checkCachedInput(&inputs[i], &cached) {
			return dst, false
		}
	}

	others, ok := dec.takeOthers(inputs)
	if !ok {
		return dst, false
	}

	encoded := dec.data[dec.off:]
	total := 0

	for i := range inputs {
		total += inputs[i].Issues
	}

	// An issue takes at least a byte per field: a larger count is damage.
	if total < 0 || total > len(encoded) {
		return dst, false
	}

	issues := slices.Grow(dst, total)

	for i := range inputs {
		line := uint32(0)

		for range inputs[i].Issues {
			line = dec.takeIssue(&issues, inputs[i].Path, line)
			if dec.err != nil {
				return dst, false
			}
		}
	}

	if c.hasNewStamps(inputs) || others != nil && c.hasNewStamps(others.inputs) {
		c.put(key, append(c.encodeInputs(inputs, others, int(fixable), len(encoded)), encoded...))
	}

	return issues, true
}

// hasNewStamps reports whether one of the files was read and is unchanged: storing its new
// stamps spares the next run from reading it.
func (c *cacheStore) hasNewStamps(inputs []packageInput) bool {
	for i := range inputs {
		if inputs[i].Src != nil && c.settled(&inputs[i]) {
			return true
		}
	}

	return false
}

// save stores the issues of key, sorted in the order of inputs. others are the files that the
// issues also depend on, nil when they were not needed.
func (c *cacheStore) save(key string, inputs []packageInput, others *otherFiles, issues []rules.Issue) {
	next, fixable := 0, 0

	for i := range inputs {
		from := next
		for next < len(issues) && issues[next].Path == inputs[i].Path {
			if issues[next].IsFixable() {
				fixable++
			}

			next++
		}

		inputs[i].Issues = next - from
	}

	if next < len(issues) {
		return // an issue outside the inputs: the entry could not hold it
	}

	buf := c.encodeInputs(inputs, others, fixable, len(issues)*cacheIssueSizeHint)
	line := uint32(0)

	for i := range issues {
		issue := &issues[i]
		if i == 0 || issue.Path != issues[i-1].Path {
			line = 0
		}

		buf = binary.AppendUvarint(buf, uint64(issue.Line-line))
		buf = binary.AppendUvarint(buf, uint64(issue.Column))
		buf = binary.AppendUvarint(buf, uint64(issue.ID))
		buf = append(buf, issue.Flags, byte(issue.Severity))
		buf = binary.AppendUvarint(buf, uint64(issue.ArgInt1))
		buf = binary.AppendUvarint(buf, uint64(issue.ArgInt2))
		buf = binary.AppendUvarint(buf, uint64(issue.EndColumn))
		buf = appendString(buf, issue.ArgStr1)
		line = issue.Line
	}

	c.put(key, buf)
}

func (c *cacheStore) put(key string, body []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.saved = append(c.saved, cacheEntry{key: key, body: body})
}

func probePackageInputs(paths []string) ([]packageInput, error) {
	inputs := make([]packageInput, len(paths))

	for i, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}

		inputs[i] = packageProbeFromInfo(path, info)
	}

	return inputs, nil
}

func packageProbeFromInfo(path string, info os.FileInfo) packageInput {
	stamp := readFileStamp(info)

	return packageInput{
		Path:               path,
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

	src, err := readfile.Into(nil, input.Path)
	if err != nil {
		return err // @serenity-ignore error-not-wrapped: the error names the file; callers add the kind
	}

	input.Src = src
	input.Hash = sha256.Sum256(src)

	return nil
}

// settled reports whether the stamps of input will tell any later change to it.
func (c *cacheStore) settled(input *packageInput) bool {
	return input.FastPathSupported && input.ChangeTimeUnixNano < c.settledBefore
}

func matchesFastPath(input, cached *packageInput) bool {
	return input.Size == cached.Size &&
		input.ModTimeUnixNano == cached.ModTimeUnixNano &&
		input.ChangeTimeUnixNano == cached.ChangeTimeUnixNano &&
		input.Device == cached.Device &&
		input.Inode == cached.Inode
}

// encodeInputs starts an entry: how many issues have a fix, the files, and the other files, if
// the issues depend on them. It leaves room for issues, the size in bytes of what follows.
func (c *cacheStore) encodeInputs(inputs []packageInput, others *otherFiles, fixable, issues int) []byte {
	buf := make([]byte, 0, len(inputs)*cacheInputSizeHint+issues)
	buf = binary.AppendUvarint(buf, uint64(fixable))
	buf = c.appendInputs(buf, inputs)

	// None at all is not the same as not having looked: one may appear.
	if others == nil {
		return append(buf, 0)
	}

	return c.appendInputs(append(buf, 1), others.inputs)
}

func (c *cacheStore) appendInputs(buf []byte, inputs []packageInput) []byte {
	buf = binary.AppendUvarint(buf, uint64(len(inputs)))

	for i := range inputs {
		input := &inputs[i]
		changed := input.ChangeTimeUnixNano

		// No file has this stamp, so the next run reads the file.
		if !c.settled(input) {
			changed = 0
		}

		buf = appendString(buf, filepath.Base(input.Path))
		buf = binary.AppendVarint(buf, input.Size)
		buf = binary.AppendVarint(buf, input.ModTimeUnixNano)
		buf = binary.AppendVarint(buf, changed)
		buf = binary.AppendUvarint(buf, input.Device)
		buf = binary.AppendUvarint(buf, input.Inode)
		buf = append(buf, input.Hash[:]...)
		buf = binary.AppendUvarint(buf, uint64(input.Issues))
	}

	return buf
}

// takeOthers reads the files next to inputs that the entry depends on, and reports whether the
// directory still has exactly those, unchanged. Few entries have any.
func (d *cacheDecoder) takeOthers(inputs []packageInput) (*otherFiles, bool) {
	if d.takeByte() == 0 {
		return nil, d.err == nil
	}

	paths := make([]string, len(inputs))
	for i := range inputs {
		paths[i] = inputs[i].Path
	}

	others, err := probeOtherFiles(paths)
	if err != nil || d.takeUvarint() != uint64(len(others)) {
		return nil, false
	}

	for i := range others {
		cached := d.takeInput()
		if d.err != nil || !checkCachedInput(&others[i], &cached) {
			return nil, false
		}
	}

	return &otherFiles{inputs: others}, d.err == nil
}

// takeInput reads what appendInputs writes for one file. Its Path is only the base name.
func (d *cacheDecoder) takeInput() packageInput {
	return packageInput{
		Path:               d.takeString(),
		Size:               d.takeVarint(),
		ModTimeUnixNano:    d.takeVarint(),
		ChangeTimeUnixNano: d.takeVarint(),
		Device:             d.takeUvarint(),
		Inode:              d.takeUvarint(),
		Hash:               d.takeHash(),
		Issues:             int(d.takeUvarint()),
	}
}

// checkCachedInput reports whether cached still describes input, and takes its hash and issue
// count from it. Equal stamps are trusted without opening the file; otherwise it is read and
// hashed.
func checkCachedInput(input, cached *packageInput) bool {
	if cached.Path != filepath.Base(input.Path) {
		return false
	}

	input.Issues = cached.Issues

	if input.FastPathSupported && matchesFastPath(input, cached) {
		input.Hash = cached.Hash
		return true
	}

	return loadSourceIntoInput(input) == nil && input.Hash == cached.Hash
}

// takeIssue appends the next issue of the file at path to issues and returns its line, which is
// stored as the distance from the line of the issue before it.
func (d *cacheDecoder) takeIssue(issues *[]rules.Issue, path string, line uint32) uint32 {
	line += uint32(d.takeUvarint())

	*issues = append(*issues, rules.Issue{
		Path:      path,
		Line:      line,
		Column:    uint32(d.takeUvarint()),
		ID:        uint16(d.takeUvarint()),
		Flags:     d.takeByte(),
		Severity:  rules.Severity(d.takeByte()),
		ArgInt1:   uint32(d.takeUvarint()),
		ArgInt2:   uint32(d.takeUvarint()),
		EndColumn: uint32(d.takeUvarint()),
		ArgStr1:   d.takeString(),
	})

	return line
}

func appendString(dst []byte, value string) []byte {
	dst = binary.AppendUvarint(dst, uint64(len(value)))
	return append(dst, value...)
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
	if length < 0 || length > len(d.data)-d.off {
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
