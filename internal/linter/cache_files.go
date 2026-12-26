package linter

import (
	"encoding/hex"
	"errors"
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
	// Outdated files are in a format that this version does not read, or are left from a run
	// that was interrupted.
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

// cacheFile is a file that Serenity wrote in the cache directory.
type cacheFile struct {
	path    string
	size    int64
	modTime time.Time
	index   cacheIndex
	// outdated is set when index could not be read from it.
	outdated bool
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

	files, err := cacheFiles(dir)
	if err != nil {
		return info, err
	}

	for _, file := range files {
		info.Bytes += file.size

		if file.outdated {
			info.OutdatedFiles++
			info.OutdatedBytes += file.size

			continue
		}

		if info.Indexes == 0 || file.modTime.Before(info.Oldest) {
			info.Oldest = file.modTime
		}

		if file.modTime.After(info.Newest) {
			info.Newest = file.modTime
		}

		info.Indexes++
		info.Packages += len(file.index.entries)
	}

	return info, nil
}

// CleanCache removes what the cache in dir has for the packages at or below paths, which are
// absolute, or everything without paths. It only touches files that Serenity wrote, since dir
// can be any directory, and removes dir if that leaves it empty. With dryRun it removes nothing
// and returns what it would.
func CleanCache(dir string, paths []string, dryRun bool) (CacheRemoval, error) {
	files, err := cacheFiles(dir)
	if err != nil {
		return CacheRemoval{}, err
	}

	if len(paths) > 0 {
		return cleanPaths(files, paths, dryRun)
	}

	var (
		removed CacheRemoval
		errs    []error
	)

	for _, file := range files {
		if !dryRun {
			if err := removeFile(file.path); err != nil {
				errs = append(errs, err)
				continue
			}
		}

		removed.Bytes += file.size
		removed.Packages += len(file.index.entries)
	}

	if !dryRun && len(files) > 0 {
		removeEmptyDirs(dir, files)
	}

	return removed, errors.Join(errs...)
}

func cleanPaths(files []cacheFile, paths []string, dryRun bool) (CacheRemoval, error) {
	var (
		removed CacheRemoval
		errs    []error
	)

	targets := make([]cleanTarget, len(paths))
	for i, path := range paths {
		targets[i] = newCleanTarget(path)
	}

	for _, file := range files {
		if file.outdated {
			continue // it cannot tell which packages it has
		}

		var kept []cacheEntry

		for _, entry := range file.index.entries {
			if !matchTargets(targets, entry.key) {
				kept = append(kept, entry)
			}
		}

		packages := len(file.index.entries) - len(kept)
		if packages == 0 {
			continue
		}

		left := cacheIndex{build: file.index.build, entries: kept}

		if !dryRun {
			if err := left.replace(file.path); err != nil {
				errs = append(errs, err)
				continue
			}
		}

		removed.Packages += packages
		removed.Bytes += file.size - left.size()
	}

	for i := range targets {
		if !targets[i].found {
			removed.NotCached = append(removed.NotCached, paths[i])
		}
	}

	return removed, errors.Join(errs...)
}

// cleanTarget is a directory to remove from the cache.
type cleanTarget struct {
	// prefixes are the directory's path, as given and without symbolic links, each ending in a
	// separator: the cache has the path that the run was given.
	prefixes []string
	found    bool
}

func newCleanTarget(path string) cleanTarget {
	prefixes := []string{withSeparator(path)}

	// It fails for a directory that is gone, whose packages can still be in the cache.
	if resolved, err := filepath.EvalSymlinks(path); err == nil && resolved != path {
		prefixes = append(prefixes, withSeparator(resolved))
	}

	return cleanTarget{prefixes: prefixes}
}

func withSeparator(path string) string {
	return strings.TrimSuffix(path, string(filepath.Separator)) + string(filepath.Separator)
}

// matchTargets reports whether key is at or below a target, and marks every one it is in.
func matchTargets(targets []cleanTarget, key string) bool {
	matched := false

	for i := range targets {
		if slices.ContainsFunc(targets[i].prefixes, func(prefix string) bool {
			return strings.HasPrefix(withSeparator(key), prefix)
		}) {
			targets[i].found, matched = true, true
		}
	}

	return matched
}

// size returns how many bytes the index takes in a file. One without entries has no file.
func (x *cacheIndex) size() int64 {
	if len(x.entries) == 0 {
		return 0
	}

	size := len(x.head())
	for _, entry := range x.entries {
		size += len(entry.body)
	}

	return int64(size)
}

// replace writes the index to path, or removes the file when there is nothing left to keep.
func (x *cacheIndex) replace(path string) error {
	if len(x.entries) == 0 {
		return removeFile(path)
	}

	return x.write(path)
}

// cacheFiles returns the files that Serenity wrote in dir, with what the indexes hold.
func cacheFiles(dir string) ([]cacheFile, error) {
	entries, err := readDir(dir)
	if err != nil {
		return nil, err
	}

	var files []cacheFile

	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())

		if entry.IsDir() {
			old, err := oldCacheFiles(path)
			if err != nil {
				return nil, err
			}

			files = append(files, old...)

			continue
		}

		file, ok, err := newCacheFile(path, entry)
		if err != nil {
			return nil, err
		}

		if ok {
			files = append(files, file)
		}
	}

	return files, nil
}

// newCacheFile describes the file at path, and reports whether it is one of the cache's.
func newCacheFile(path string, entry fs.DirEntry) (cacheFile, bool, error) {
	name := entry.Name()
	isIndex := isHashName(name, cacheIndexExt)

	if !entry.Type().IsRegular() || !isIndex && !isTempName(name) {
		return cacheFile{}, false, nil
	}

	file, ok, err := statCacheFile(path, entry)
	if !ok || err != nil {
		return file, false, err
	}

	if !isIndex {
		return file, time.Since(file.modTime) > tempFileAge, nil
	}

	file.index, file.outdated, err = readCacheIndex(path)
	if errors.Is(err, fs.ErrNotExist) {
		return file, false, nil
	}

	return file, err == nil, err
}

// oldCacheFiles returns the files in dir that are in the format before the index.
func oldCacheFiles(dir string) ([]cacheFile, error) {
	shard := filepath.Base(dir)
	if len(shard) != oldShardChars {
		return nil, nil
	}

	entries, err := readDir(dir)
	if err != nil {
		return nil, err
	}

	var files []cacheFile

	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !isHashName(name, oldEntryExt) || !strings.HasPrefix(name, shard) {
			continue
		}

		file, ok, err := statCacheFile(filepath.Join(dir, name), entry)
		if err != nil {
			return nil, err
		}

		if ok {
			files = append(files, file)
		}
	}

	return files, nil
}

// statCacheFile describes a file that is not known to be an index. ok is false when it is gone:
// a run may replace its files at any time.
func statCacheFile(path string, entry fs.DirEntry) (file cacheFile, ok bool, err error) {
	info, err := entry.Info()
	if errors.Is(err, fs.ErrNotExist) {
		return file, false, nil
	}

	if err != nil {
		return file, false, err
	}

	return cacheFile{path: path, size: info.Size(), modTime: info.ModTime(), outdated: true}, true, nil
}

// readDir is os.ReadDir, with nothing in a directory that does not exist.
func readDir(dir string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	return entries, err
}

// isHashName reports whether name is a hash, as the cache names its files, and ext.
func isHashName(name, ext string) bool {
	hash, ok := strings.CutSuffix(name, ext)
	if !ok || len(hash) != hex.EncodedLen(cacheHashSize) {
		return false
	}

	_, err := hex.DecodeString(hash)

	return err == nil
}

// isTempName reports whether name is what write calls an index until it is complete.
func isTempName(name string) bool {
	index, _, ok := strings.Cut(name, cacheIndexExt+".")

	return ok && strings.HasSuffix(name, cacheTempExt) && isHashName(index, "")
}

// removeFile removes the file at path, unless it is already gone.
func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err // @serenity-ignore error-not-wrapped: the error names the file
	}

	return nil
}

// removeEmptyDirs removes the directories that held files, and then dir, if nothing is left in
// them: os.Remove fails for a directory with files. A dir that is a symbolic link stays.
func removeEmptyDirs(dir string, files []cacheFile) {
	for _, file := range files {
		if shard := filepath.Dir(file.path); shard != dir {
			_ = os.Remove(shard)
		}
	}

	if info, err := os.Lstat(dir); err == nil && info.IsDir() {
		_ = os.Remove(dir)
	}
}
