package linter

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

const (
	// v17: files with suppressions tell the days on which they have their issues.
	cacheSchemaVersion = "v17"
	cacheHashSize      = sha256.Size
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

// cacheOrigin is what the caches of all the projects of a run have in common.
type cacheOrigin struct {
	dir string // "" when there is none
	// build identifies the executable. Another one may have other rules, so it starts over.
	build string
	// settledBefore: the stamps of files changed since, in Unix nanoseconds, are not stored.
	settledBefore int64
	today         rules.Day
	// goVersion returns the version of Go for the code of a folder, as goVersions has it.
	goVersion func(dir string) int
}

// cacheStore keeps the issues of every package of a project in one index file, read whole when a run gets to
// the first of them and replaced when it ends, if a package changed. A nil one keeps nothing.
type cacheStore struct {
	cacheOrigin
	// path names the index after the project and its config, so configs do not evict each other.
	path string

	opening sync.Once    // see ready
	entries []cacheEntry // sorted by key; they alias the file's bytes
	// found has whether this run looked up the package of each entry, which is still there then. It is
	// not in the entries because the workers write it while others search them.
	found []bool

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
	Path string
	readfile.Stamp
	Src    []byte
	Hash   [cacheHashSize]byte
	Issues int // how many the cache holds for the file
	outcome
}

// errCacheDamaged is what reading an entry that is not whole gives.
var errCacheDamaged = errors.New("the cache is damaged")

// varintContinuation is the bit set in every byte of a varint but its last.
const varintContinuation = 0x80

// cacheDecoder reads a cache entry. The take methods keep the first error in err and return
// zero values after it, so a reader checks err once after a group of reads.
type cacheDecoder struct {
	data []byte
	off  int
	err  error
	// edits are those read so far, and size is that of the file they are for.
	edits []*rules.Edit
	size  uint64
}

func newCacheOrigin(today rules.Day, goVersion func(dir string) int) cacheOrigin {
	dir, _ := resolveCacheDir() // without a folder there is no cache

	return cacheOrigin{
		dir:           dir,
		build:         version.Version + ":" + binaryIdentity(),
		settledBefore: time.Now().Add(-racyWindow).UnixNano(),
		today:         today,
		goVersion:     goVersion,
	}
}

// cacheOf returns the cache for a config, or nil without one. Two configs that find the same issues share theirs.
func (l *Linter) cacheOf(cfg *rules.Config) *cacheStore {
	if cfg.Cache.Off || l.origin().dir == "" {
		return nil
	}

	c := &cacheStore{cacheOrigin: l.origin()}
	c.path = filepath.Join(c.dir, cacheConfigHash(cfg)+cacheIndexExt)

	for _, p := range l.projects {
		if p.cache != nil && p.cache.path == c.path {
			return p.cache
		}
	}

	return c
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

// cacheConfigHash identifies the project and what its config makes of the issues of a file. The
// rest of the config only decides which files and which of their issues a run shows. The name of the
// preset stands for its rules, which only another build has different.
func cacheConfigHash(cfg *rules.Config) string {
	// Root decides which files the globs match. Without a config there is none, and the working
	// directory stands for the project.
	root := cfg.Root
	if root == "" {
		root, _ = os.Getwd()
	}

	linter, preset := cfg.Linter, config.PresetRules(cfg.Linter.Preset)
	linter.Rules = rules.RuleSet{}

	for name, rule := range cfg.Linter.Rules {
		if rule != preset[name] {
			linter.Rules[name] = rule
		}
	}

	data, err := json.Marshal(struct {
		Schema    string
		Linter    rules.LinterConfig
		Generated string
		Root      string
	}{cacheSchemaVersion, linter, cfg.Files.Generated, root})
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

// ready reads the index, once in a run, and reports whether it held any entry.
func (c *cacheStore) ready() bool {
	if c == nil {
		return false
	}

	c.opening.Do(c.open)

	return len(c.entries) > 0
}

// open reads the index. A missing, damaged or outdated one leaves the cache empty.
func (c *cacheStore) open() {
	c.entries, c.found, c.saved = nil, nil, nil

	if build, entries, ok := readCacheIndex(c.path); ok && build == c.build {
		c.entries, c.found = entries, make([]bool, len(entries))
	}
}

// close replaces the index when this run saved an entry. Entries it did not touch stay, unless
// what they describe is gone. The next run reads the index again.
func (c *cacheStore) close() error {
	if c == nil {
		return nil
	}

	c.opening = sync.Once{}

	if len(c.saved) == 0 {
		return nil
	}

	slices.SortFunc(c.saved, func(a, b cacheEntry) int { return strings.Compare(a.key, b.key) })

	all := make([]cacheEntry, 0, len(c.saved)+len(c.entries))
	saved := c.saved

	// Both are sorted. A saved entry replaces the one with its key.
	for i, entry := range c.entries {
		for len(saved) > 0 && saved[0].key < entry.key {
			all, saved = append(all, saved[0]), saved[1:]
		}

		if len(saved) > 0 && saved[0].key == entry.key {
			continue
		}

		if !c.found[i] {
			if _, err := os.Lstat(entry.key); err != nil {
				continue
			}
		}

		all = append(all, entry)
	}

	c.saved = nil

	return writeCacheIndex(c.path, c.build, append(all, saved...))
}

// load appends the stored issues of key to dst when its files are still the ones in inputs, which
// get the number of issues that their comments suppress. others are the files that the issues also
// depend on, nil when they do not. entries are those of the folder of the files, nil to read it.
func (c *cacheStore) load(
	key string, entries []os.DirEntry, inputs []packageInput, dst []rules.Issue,
) (issues []rules.Issue, others *otherFiles, ok bool) {
	c.ready()

	i, found := slices.BinarySearchFunc(c.entries, key, func(e cacheEntry, key string) int {
		return strings.Compare(e.key, key)
	})
	if !found {
		return dst, nil, false
	}

	c.found[i] = true
	dec := cacheDecoder{data: c.entries[i].body}

	if dec.takeUvarint() != uint64(len(inputs)) {
		return dst, nil, false
	}

	for i := range inputs {
		cached := dec.takeInput()
		if dec.err != nil || !cached.days.Has(c.today) || !checkCachedInput(&inputs[i], &cached) {
			return dst, nil, false
		}
	}

	if others, ok = dec.takeOthers(entries, inputs); !ok {
		return dst, nil, false
	}

	goMinor := int(dec.takeUvarint())
	if goMinor != 0 && goMinor != c.goVersion(filepath.Dir(inputs[0].Path)) {
		return dst, nil, false
	}

	encoded := dec.data[dec.off:]

	if issues, ok = dec.takeIssues(inputs, dst); !ok {
		return dst, nil, false
	}

	if c.hasNewStamps(inputs) || others != nil && c.hasNewStamps(others.inputs) {
		c.put(key, append(c.encodeSources(sources{inputs, others, goMinor}, len(encoded)), encoded...))
	}

	return issues, others, true
}

// takeIssues appends the issues of the files in inputs to dst.
func (d *cacheDecoder) takeIssues(inputs []packageInput, dst []rules.Issue) (issues []rules.Issue, ok bool) {
	total := 0

	for i := range inputs {
		total += inputs[i].Issues
	}

	// An issue takes at least a byte per field: a larger count is damage.
	if total < 0 || total > len(d.data)-d.off {
		return dst, false
	}

	issues = slices.Grow(dst, total)

	for i := range inputs {
		line := uint32(0)
		d.size = uint64(inputs[i].Size)

		for range inputs[i].Issues {
			line = d.takeIssue(&issues, inputs[i].Path, line)
			if d.err != nil {
				return dst, false
			}
		}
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

// sources is what the issues of a package come from.
type sources struct {
	inputs []packageInput
	// others are the files next to these that the issues also depend on, or nil when they do not, and
	// goMinor is the version of Go that a rule asked for, or 0.
	others  *otherFiles
	goMinor int
}

// save stores the issues of each file of a package.
func (c *cacheStore) save(key string, from sources, issues [][]rules.Issue) {
	total := 0

	for i := range from.inputs {
		from.inputs[i].Issues = len(issues[i])
		total += len(issues[i])
	}

	buf := c.encodeSources(from, total*cacheIssueSizeHint)

	edits := editEncoder{}

	for _, issues := range issues {
		line := uint32(0)

		for i := range issues {
			issue := &issues[i]

			buf = binary.AppendUvarint(buf, uint64(issue.Line-line))
			buf = binary.AppendUvarint(buf, uint64(issue.Column))
			buf = binary.AppendUvarint(buf, uint64(issue.ID))
			buf = append(buf, issue.Flags&^rules.IssueOldFlag, byte(issue.Severity))
			buf = binary.AppendUvarint(buf, uint64(issue.ArgInt1))
			buf = binary.AppendUvarint(buf, uint64(issue.ArgInt2))
			buf = binary.AppendUvarint(buf, uint64(issue.EndColumn))
			buf = appendString(buf, issue.ArgStr1)
			line = issue.Line

			if issue.IsFixable() {
				buf = edits.append(buf, issue.Fix)
			}
		}
	}

	c.put(key, buf)
}

func (c *cacheStore) put(key string, body []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.saved = append(c.saved, cacheEntry{key: key, body: body})
}

// probePackageInputs appends the files at paths to dst, without their texts.
func probePackageInputs(dst []packageInput, paths []string) ([]packageInput, error) {
	dst = slices.Grow(dst, len(paths))

	for _, path := range paths {
		stamp, err := readfile.Stat(path)
		if err != nil {
			return nil, err
		}

		dst = append(dst, packageInput{Path: path, Stamp: stamp})
	}

	return dst, nil
}

func loadPackageSources(inputs []packageInput) error {
	for i := range inputs {
		if err := loadSourceIntoInput(&inputs[i]); err != nil {
			return err // @serenity-ignore no-unwrapped-errors: callers add the path and the error kind
		}
	}

	return nil
}

func loadSourceIntoInput(input *packageInput) error {
	if input.Src != nil {
		return nil
	}

	src, err := readfile.File(input.Path)
	if err != nil {
		return err // @serenity-ignore no-unwrapped-errors: the error names the file; callers add the kind
	}

	input.Src = src
	input.Hash = sha256.Sum256(src)

	return nil
}

// settled reports whether the stamp of input will tell any later change to it.
func (c *cacheStore) settled(input *packageInput) bool {
	return readfile.HasChangeTime && input.ChangeTime < c.settledBefore
}

// encodeSources starts an entry whose issues take that many bytes.
func (c *cacheStore) encodeSources(from sources, issues int) []byte {
	buf := make([]byte, 0, len(from.inputs)*cacheInputSizeHint+issues)
	buf = c.appendInputs(buf, from.inputs)

	// None at all is not the same as not having looked: one may appear.
	if buf = appendBool(buf, from.others != nil); from.others != nil {
		buf = c.appendInputs(buf, from.others.inputs)
	}

	return binary.AppendUvarint(buf, uint64(from.goMinor))
}

func (c *cacheStore) appendInputs(buf []byte, inputs []packageInput) []byte {
	buf = binary.AppendUvarint(buf, uint64(len(inputs)))

	for i := range inputs {
		input := &inputs[i]
		changed := input.ChangeTime

		// No file has this stamp, so the next run reads the file.
		if !c.settled(input) {
			changed = 0
		}

		buf = appendString(buf, filepath.Base(input.Path))
		buf = binary.AppendVarint(buf, input.Size)
		buf = binary.AppendVarint(buf, input.ModTime)
		buf = binary.AppendVarint(buf, changed)
		buf = binary.AppendUvarint(buf, input.Device)
		buf = binary.AppendUvarint(buf, input.Inode)
		buf = append(buf, input.Hash[:]...)
		buf = binary.AppendUvarint(buf, uint64(input.Issues))
		buf = appendBool(buf, input.depends)

		if buf = binary.AppendUvarint(buf, uint64(input.suppressed)); input.suppressed > 0 {
			buf = binary.AppendUvarint(buf, uint64(input.days.From))
			buf = binary.AppendUvarint(buf, uint64(input.days.To))
		}
	}

	return buf
}

// takeOthers reads the files next to inputs that the entry depends on, and reports whether the
// directory, whose entries are nil until something reads it, still has exactly those, unchanged. Few
// packages have any.
func (d *cacheDecoder) takeOthers(entries []os.DirEntry, inputs []packageInput) (*otherFiles, bool) {
	if d.takeByte() == 0 {
		return nil, d.err == nil
	}

	in := folder{filepath.Dir(inputs[0].Path), entries}

	others, err := probeOtherFiles(nil, nil, in, func(name string) bool {
		_, found := slices.BinarySearchFunc(inputs, name, func(input packageInput, name string) int {
			return strings.Compare(filepath.Base(input.Path), name)
		})

		return found
	})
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
func (d *cacheDecoder) takeInput() (input packageInput) {
	input.Path = d.takeString()
	input.Stamp = readfile.Stamp{
		Size:       d.takeVarint(),
		ModTime:    d.takeVarint(),
		ChangeTime: d.takeVarint(),
		Device:     d.takeUvarint(),
		Inode:      d.takeUvarint(),
	}
	copy(input.Hash[:], d.take(cacheHashSize))
	input.Issues, input.depends = int(d.takeUvarint()), d.takeByte() != 0

	if input.suppressed = int(d.takeUvarint()); input.suppressed > 0 {
		input.days = rules.Days{From: rules.Day(d.takeUvarint()), To: rules.Day(d.takeUvarint())}
	}

	return input
}

// checkCachedInput reports whether cached still describes input, and takes its hash and issue
// counts from it. Equal stamps are trusted without opening the file; otherwise it is read and
// hashed.
func checkCachedInput(input, cached *packageInput) bool {
	if cached.Path != filepath.Base(input.Path) {
		return false
	}

	input.Issues, input.outcome = cached.Issues, cached.outcome

	if readfile.HasChangeTime && input.Stamp == cached.Stamp {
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

	if issue := &(*issues)[len(*issues)-1]; issue.IsFixable() {
		issue.Fix = d.takeFix()
	}

	return line
}

func appendBool(dst []byte, value bool) []byte {
	if value {
		return append(dst, 1)
	}

	return append(dst, 0)
}

func appendString(dst []byte, value string) []byte {
	dst = binary.AppendUvarint(dst, uint64(len(value)))
	return append(dst, value...)
}

// take returns the next n bytes, or nil when there are not that many.
func (d *cacheDecoder) take(n uint64) []byte {
	if d.err != nil || n > uint64(len(d.data)-d.off) {
		d.err = errCacheDamaged
		return nil
	}

	start := d.off
	d.off += int(n)

	return d.data[start:d.off]
}

func (d *cacheDecoder) takeByte() byte {
	if data := d.take(1); data != nil {
		return data[0]
	}

	return 0
}

// takeString returns a string that aliases the data.
func (d *cacheDecoder) takeString() string {
	data := d.take(d.takeUvarint())

	return unsafe.String(unsafe.SliceData(data), len(data))
}

func (d *cacheDecoder) takeUvarint() uint64 {
	// Most values (columns, rule ids, small counts) fit in the first byte.
	if d.err == nil && d.off < len(d.data) && d.data[d.off] < varintContinuation {
		d.off++
		return uint64(d.data[d.off-1])
	}

	value, n := binary.Uvarint(d.data[d.off:])
	if n <= 0 || d.err != nil {
		d.err = errCacheDamaged
		return 0
	}

	d.off += n

	return value
}

// takeVarint undoes the zigzag encoding of binary.AppendVarint, which keeps small numbers short
// whatever their sign.
func (d *cacheDecoder) takeVarint() int64 {
	value := d.takeUvarint()

	return int64(value>>1) ^ -int64(value&1)
}
