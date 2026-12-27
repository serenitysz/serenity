package linter

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	cacheIndexExt = ".idx"
	cacheTempExt  = ".tmp"
	// Before the index, each package had a file of its own, in a directory named after the
	// first characters of the file's name.
	oldEntryExt   = ".bin"
	oldShardChars = 2
	// hashChars is the length of the hash, in hexadecimal, that names every file.
	hashChars = 2 * cacheHashSize
	// tempFileAge is how old a temporary file must be to be a leftover: a run that is still
	// writing one renames it within moments.
	tempFileAge = time.Minute
)

// CacheInfo describes the files of the cache.
type CacheInfo struct {
	Bytes    int64 // every file, the outdated ones included
	Indexes  int   // one per project and config
	Packages int
	// Oldest and Newest are when an index was last written. Zero without one.
	Oldest, Newest time.Time
	// Outdated files are ones that this version cannot read, such as those in the format of
	// another one, or that are left from a run that was interrupted.
	OutdatedFiles int
	OutdatedBytes int64
}

// CacheRemoval is what CleanCache removed.
type CacheRemoval struct {
	Bytes    int64
	Packages int
	// NotCached are the paths that the cache had nothing for.
	NotCached []string
}

// CacheDir returns the absolute path of the cache directory, which may not exist.
func CacheDir() (string, error) {
	dir, err := resolveCacheDir()
	if err != nil {
		return "", err
	}

	return filepath.Abs(dir)
}

// ReadCacheInfo describes the cache in dir. One that does not exist is empty.
func ReadCacheInfo(dir string) (CacheInfo, error) {
	var info CacheInfo

	err := eachCacheFile(dir, func(file *cacheFile) error {
		info.Bytes += file.size

		if file.outdated() {
			info.OutdatedFiles++
			info.OutdatedBytes += file.size

			return nil
		}

		if info.Indexes == 0 || file.modTime.Before(info.Oldest) {
			info.Oldest = file.modTime
		}

		if info.Indexes == 0 || file.modTime.After(info.Newest) {
			info.Newest = file.modTime
		}

		info.Indexes++
		info.Packages += file.packages

		return nil
	})

	return info, err
}

// CleanCache removes what the cache in dir has for the packages at or below paths, which are
// absolute, or everything without paths. It only touches files that Serenity wrote, since dir
// can be any directory, and removes dir if that leaves it empty. With dryRun it removes nothing
// and returns what it would. It goes on after an error, and returns them all.
func CleanCache(dir string, paths []string, dryRun bool) (CacheRemoval, error) {
	if len(paths) > 0 {
		return cleanPaths(dir, paths, dryRun)
	}

	var (
		removed CacheRemoval
		dirs    []string // of the files removed
	)

	err := eachCacheFile(dir, func(file *cacheFile) error {
		if !dryRun {
			if err := file.remove(); err != nil {
				return err // @serenity-ignore no-unwrapped-errors: the error names the file
			}

			if len(dirs) == 0 || dirs[len(dirs)-1] != file.dir {
				dirs = append(dirs, file.dir)
			}
		}

		removed.Bytes += file.size
		removed.Packages += file.packages

		return nil
	})

	if len(dirs) > 0 {
		removeEmptyDirs(dir, dirs)
	}

	return removed, err
}

func cleanPaths(dir string, paths []string, dryRun bool) (CacheRemoval, error) {
	var (
		removed CacheRemoval
		cut     indexCut
	)

	targets := make([]cleanTarget, len(paths))
	for i, path := range paths {
		targets[i].path, targets[i].resolved = path, resolveLinks(path)
	}

	err := eachCacheFile(dir, func(file *cacheFile) error {
		if file.outdated() {
			return nil // it cannot tell which packages it has
		}

		if err := cut.from(file, targets); err != nil || cut.packages == 0 {
			return err // @serenity-ignore no-unwrapped-errors: the error names the file
		}

		if !dryRun {
			if err := cut.apply(file); err != nil {
				return err // @serenity-ignore no-unwrapped-errors: the error names the file
			}
		}

		removed.Packages += cut.packages
		removed.Bytes += file.size - cut.size

		for i := range targets {
			targets[i].found = targets[i].found || targets[i].matched
		}

		return nil
	})

	for i := range targets {
		if !targets[i].found {
			removed.NotCached = append(removed.NotCached, paths[i])
		}
	}

	return removed, err
}

// cleanTarget is a directory to remove from the cache.
type cleanTarget struct {
	path string
	// resolved is path without symbolic links: the cache has the path that the run was given.
	resolved string
	matched  bool // by a package of the index being read
	found    bool // in an index
}

// resolveLinks returns path without symbolic links. The end of it may not exist: the cache can
// have packages of a directory that is gone.
func resolveLinks(path string) string {
	gone := ""

	for dir := path; ; {
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(resolved, gone)
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return path
		}

		gone = filepath.Join(filepath.Base(dir), gone)
		dir = parent
	}
}

// matchTargets reports whether key is at or below a target, and marks every one it is in.
func matchTargets(targets []cleanTarget, key string) bool {
	matched := false

	for i := range targets {
		if t := &targets[i]; isWithin(key, t.path) || isWithin(key, t.resolved) {
			t.matched, matched = true, true
		}
	}

	return matched
}

// isWithin reports whether path is dir or below it. Both are clean, so only a root ends in a
// separator.
func isWithin(path, dir string) bool {
	return strings.HasPrefix(path, dir) &&
		(len(path) == len(dir) || os.IsPathSeparator(path[len(dir)]) || os.IsPathSeparator(dir[len(dir)-1]))
}

// indexCut is an index without some of its packages. Its buffers are used again for the next one.
type indexCut struct {
	packages int   // how many it leaves out
	size     int64 // what stays, 0 when that is nothing
	old      []byte
	head     []byte
	bodies   []span // the ones that stay
}

// span is a stretch of a file.
type span struct{ off, size int64 }

// from reads the keys of the index in file, and leaves out the packages in targets. It leaves
// out none of a damaged one: a run starts it over, and cleaning everything removes it.
func (c *indexCut) from(file *cacheFile, targets []cleanTarget) error {
	c.packages, c.size, c.bodies = 0, 0, c.bodies[:0]

	for i := range targets {
		targets[i].matched = false
	}

	c.old = slices.Grow(c.old[:0], int(file.head))[:file.head]

	if _, err := file.index.ReadAt(c.old, 0); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: the error names the file
	}

	keys, _ := file.readKeys(c.old)
	c.head = append(c.head[:0], c.old[:keys.dec.off]...) // the build stays

	left := indexHeader{}
	off := file.head

	for range file.packages {
		start := keys.dec.off

		key, size, ok := keys.next()
		if !ok {
			break // done is false too
		}

		if matchTargets(targets, key) {
			c.packages++
		} else {
			left.packages++
			left.bodies += size
			c.head = append(c.head, c.old[start:keys.dec.off]...)
			c.keep(span{off: off, size: size})
		}

		off += size
	}

	if !keys.done() {
		c.packages = 0
		return nil
	}

	if left.packages > 0 {
		left.head = int64(len(c.head))
		left.put(c.head)
		c.size = left.head + left.bodies
	}

	return nil
}

// keep adds body to the ones that stay, in one stretch with the one before it if they touch.
func (c *indexCut) keep(body span) {
	if last := len(c.bodies) - 1; last >= 0 && c.bodies[last].off+c.bodies[last].size == body.off {
		c.bodies[last].size += body.size
		return
	}

	c.bodies = append(c.bodies, body)
}

// apply replaces the index in file with what stays, or removes it when that is nothing.
func (c *indexCut) apply(file *cacheFile) error {
	if c.size == 0 {
		return file.remove()
	}

	return replaceIndex(file.path(), func(out *os.File) error {
		_, err := out.Write(c.head)

		for _, body := range c.bodies {
			if err == nil {
				_, err = file.index.Seek(body.off, io.SeekStart)
			}

			if err == nil {
				_, err = io.CopyN(out, file.index, body.size) // the kernel copies it, on Linux
			}
		}

		// Windows cannot replace a file that is open.
		return errors.Join(err, file.index.Close())
	})
}

// cacheFile is a file that Serenity wrote in the cache directory.
type cacheFile struct {
	dir, name string
	size      int64
	modTime   time.Time
	// index is open while the file is visited. It is nil, and the header zero, when outdated.
	index *os.File
	indexHeader
}

func (f *cacheFile) path() string   { return filepath.Join(f.dir, f.name) }
func (f *cacheFile) outdated() bool { return f.index == nil }

// remove removes the file, unless it is already gone.
func (f *cacheFile) remove() error {
	if f.index != nil {
		_ = f.index.Close() // Windows cannot remove a file that is open
	}

	if err := os.Remove(f.path()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err // @serenity-ignore no-unwrapped-errors: the error names the file
	}

	return nil
}

// eachCacheFile calls visit for every file that Serenity wrote in dir, those of a directory
// together, and joins the errors.
func eachCacheFile(dir string, visit func(*cacheFile) error) error {
	entries, err := readDir(dir)
	if err != nil {
		return err // @serenity-ignore no-unwrapped-errors: the error names the directory
	}

	var (
		errs   []error
		header [indexHeaderSize]byte
	)

	see := func(dir string, entry fs.DirEntry, isIndex bool) {
		file := cacheFile{dir: dir, name: entry.Name()}
		if !file.open(entry, isIndex, header[:]) {
			return
		}

		if err := visit(&file); err != nil {
			errs = append(errs, err)
		}

		if file.index != nil {
			_ = file.index.Close()
		}
	}

	for _, entry := range entries {
		name := entry.Name()

		switch {
		case entry.IsDir():
			if len(name) != oldShardChars || !isHex(name) {
				continue
			}

			// A directory that cannot be read is not one of the cache's.
			shard := filepath.Join(dir, name)
			old, _ := readDir(shard)

			for _, entry := range old {
				if entry.Type().IsRegular() && isHashName(entry.Name(), oldEntryExt) && entry.Name()[:oldShardChars] == name {
					see(shard, entry, false)
				}
			}
		case !entry.Type().IsRegular():
		case isHashName(name, cacheIndexExt):
			see(dir, entry, true)
		case isTempName(name):
			see(dir, entry, false)
		}
	}

	return errors.Join(errs...)
}

// open fills in what the file is, reading the header of an index into buf. It is false when there
// is nothing to visit: a run may replace its files at any time, or still be writing one.
func (f *cacheFile) open(entry fs.DirEntry, isIndex bool, buf []byte) bool {
	info, err := entry.Info()
	if err != nil {
		return false
	}

	f.size, f.modTime = info.Size(), info.ModTime()

	if !isIndex {
		return !strings.HasSuffix(f.name, cacheTempExt) || time.Since(f.modTime) > tempFileAge
	}

	file, err := os.Open(f.path())
	if err != nil {
		return !errors.Is(err, fs.ErrNotExist)
	}

	// The file may not be the one that entry had.
	if info, err := file.Stat(); err == nil {
		f.size, f.modTime = info.Size(), info.ModTime()
	}

	n, _ := file.ReadAt(buf, 0)

	header, ok := parseIndexHeader(buf[:n], f.size)
	if !ok {
		_ = file.Close()
		return true
	}

	f.index, f.indexHeader = file, header

	return true
}

// readDir is os.ReadDir without sorting, and with nothing in a directory that does not exist.
func readDir(dir string) ([]fs.DirEntry, error) {
	file, err := os.Open(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	entries, err := file.ReadDir(-1)

	return entries, errors.Join(err, file.Close())
}

// isHashName reports whether name is a hash, as the cache names its files, and ext.
func isHashName(name, ext string) bool {
	return len(name) == hashChars+len(ext) && name[hashChars:] == ext && isHex(name[:hashChars])
}

// isTempName reports whether name is what replaceIndex calls an index until it is complete.
func isTempName(name string) bool {
	return len(name) > hashChars && isHex(name[:hashChars]) &&
		strings.HasPrefix(name[hashChars:], cacheIndexExt+".") && strings.HasSuffix(name, cacheTempExt)
}

// isHex reports whether s only has the digits that hex.EncodeToString writes.
func isHex(s string) bool {
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}

	return true
}

// removeEmptyDirs removes dirs, and then dir, if nothing is left in them: os.Remove fails for a
// directory with files. A dir that is a symbolic link stays.
func removeEmptyDirs(dir string, dirs []string) {
	for _, sub := range dirs {
		if sub != dir {
			_ = os.Remove(sub)
		}
	}

	if info, err := os.Lstat(dir); err == nil && info.IsDir() {
		_ = os.Remove(dir)
	}
}
