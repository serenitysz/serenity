package linter

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func hashName(digit string) string { return strings.Repeat(digit, cacheHashSize*2) }

// writeIndex writes an index with an entry for each key.
func writeIndex(t *testing.T, path string, keys ...string) {
	t.Helper()

	slices.Sort(keys)

	entries := make([]cacheEntry, len(keys))
	for i, key := range keys {
		entries[i] = cacheEntry{key: key, body: []byte("body of " + key)}
	}

	if err := writeCacheIndex(path, "build", entries); err != nil {
		t.Fatal(err)
	}
}

// listFiles returns the paths and contents of everything below dir.
func listFiles(t *testing.T, dir string) map[string]string {
	t.Helper()

	files := map[string]string{}
	root := os.DirFS(dir)

	names, err := fs.Glob(root, "*")
	for _, pattern := range []string{"*/*", "*/*/*"} {
		more, globErr := fs.Glob(root, pattern)
		names, err = append(names, more...), errors.Join(err, globErr)
	}

	if err != nil {
		t.Fatal(err)
	}

	for _, name := range names {
		if data, err := fs.ReadFile(root, name); err == nil { // it is not a directory
			files[name] = string(data)
		}
	}

	return files
}

func cleanCache(t *testing.T, dir string, paths []string, dryRun bool) CacheRemoval {
	t.Helper()

	removed, err := CleanCache(dir, paths, dryRun)
	if err != nil {
		t.Fatal(err)
	}

	return removed
}

// The cache directory can be any directory, such as the one of the project.
func TestCleanCacheRemovesOnlyWhatSerenityWrote(t *testing.T) {
	theirs := map[string]string{
		"main.go":                         "package main\n",
		"notes.idx":                       "x",
		"12345.tmp":                       "x",
		hashName("a") + ".txt":            "x",
		hashName("g") + ".idx":            "x", // not hexadecimal
		"ab/main.go":                      "package ab\n",
		"ab/" + hashName("c") + ".bin":    "x", // not in the directory for its name
		"data/" + hashName("d") + ".bin":  "x",
		"sub/ab/" + hashName("a") + "bin": "x",
	}
	old := map[string]string{
		"aa/" + hashName("a") + ".bin":  "old entry",
		"bb/" + hashName("b") + ".bin":  "old entry",
		hashName("1") + ".idx":          "SRC7 another format",
		hashName("2") + ".idx":          "", // cut short
		hashName("3") + ".idx.4242.tmp": "half an ind",
	}

	files := map[string]string{}
	for _, group := range []map[string]string{theirs, old} {
		for name, content := range group {
			files[name] = content
		}
	}

	dir := writeFiles(t, files)
	writeIndex(t, filepath.Join(dir, hashName("e")+".idx"), "/p", "/p/a")

	hourAgo := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(dir, hashName("3")+".idx.4242.tmp"), hourAgo, hourAgo); err != nil {
		t.Fatal(err)
	}

	info, err := ReadCacheInfo(dir)
	if err != nil {
		t.Fatal(err)
	}

	if info.Indexes != 1 || info.Packages != 2 || info.OutdatedFiles != len(old) {
		t.Fatalf("got %+v, want 1 index, 2 packages and %d outdated files", info, len(old))
	}

	before := listFiles(t, dir)

	planned := cleanCache(t, dir, nil, true)
	if after := listFiles(t, dir); !reflect.DeepEqual(after, before) {
		t.Fatalf("a dry run changed the directory: %v", after)
	}

	removed := cleanCache(t, dir, nil, false)
	if !reflect.DeepEqual(removed, planned) || removed.Packages != 2 || removed.Bytes != info.Bytes {
		t.Fatalf("removed %+v, planned %+v, of %+v", removed, planned, info)
	}

	if left := listFiles(t, dir); !reflect.DeepEqual(left, theirs) {
		t.Fatalf("left %v, want %v", left, theirs)
	}

	if _, err := os.Stat(filepath.Join(dir, "aa")); !os.IsNotExist(err) {
		t.Fatalf("an empty directory of the old format is still there: %v", err)
	}
}

func TestCleanCacheRemovesTheDirectoryItEmpties(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache")
	writeIndex(t, filepath.Join(dir, hashName("a")+".idx"), "/p")

	if removed := cleanCache(t, dir, nil, false); removed.Packages != 1 {
		t.Fatalf("got %+v", removed)
	}

	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the directory is still there: %v", err)
	}

	// Without a cache there is nothing to do, and that is no error.
	if removed := cleanCache(t, dir, nil, false); removed.Bytes != 0 {
		t.Fatalf("got %+v", removed)
	}

	if info, err := ReadCacheInfo(dir); err != nil || info != (CacheInfo{}) {
		t.Fatalf("got %+v, %v", info, err)
	}

	// An empty directory that Serenity did not empty stays.
	empty := t.TempDir()
	cleanCache(t, empty, nil, false)

	if _, err := os.Stat(empty); err != nil {
		t.Fatal(err)
	}
}

func TestCleanCacheKeepsARunningWriteAndALinkedDirectory(t *testing.T) {
	target := writeFiles(t, map[string]string{hashName("a") + ".idx.7.tmp": "being written"})
	writeIndex(t, filepath.Join(target, hashName("a")+".idx"), "/p")

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}

	if removed := cleanCache(t, link, nil, false); removed.Packages != 1 {
		t.Fatalf("got %+v", removed)
	}

	if left := listFiles(t, target); len(left) != 1 {
		t.Fatalf("left %v, want the file being written", left)
	}

	if _, err := os.Lstat(link); err != nil {
		t.Fatal(err)
	}
}

func TestCleanCacheByPath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "work") // it does not exist
	at := func(parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }

	dir := t.TempDir()
	mixed := filepath.Join(dir, hashName("a")+".idx")
	whole := filepath.Join(dir, hashName("b")+".idx")

	writeIndex(t, mixed, at("api"), at("api", "http"), at("api", "http", "x.go"), at("apis"), at("web"))
	writeIndex(t, whole, at("api"))

	paths := []string{at("api"), at("nothing")}
	before, err := ReadCacheInfo(dir)
	if err != nil {
		t.Fatal(err)
	}

	planned := cleanCache(t, dir, paths, true)
	removed := cleanCache(t, dir, paths, false)

	if !reflect.DeepEqual(planned, removed) {
		t.Fatalf("planned %+v, removed %+v", planned, removed)
	}

	if removed.Packages != 4 || !slices.Equal(removed.NotCached, paths[1:]) {
		t.Fatalf("got %+v", removed)
	}

	after, err := ReadCacheInfo(dir)
	if err != nil {
		t.Fatal(err)
	}

	if after.Indexes != 1 || after.Packages != 2 || after.Bytes != before.Bytes-removed.Bytes {
		t.Fatalf("before %+v, removed %+v, after %+v", before, removed, after)
	}

	build, entries, ok := readCacheIndex(mixed)
	if !ok || build != "build" || len(entries) != 2 {
		t.Fatalf("got %q, %v, %v", build, entries, ok)
	}

	for i, want := range []string{at("apis"), at("web")} {
		if got := entries[i]; got.key != want || string(got.body) != "body of "+want {
			t.Fatalf("entry %d is %q with %q", i, got.key, got.body)
		}
	}
}

// The runs after a partial clean lint the packages that are gone, and only those.
func TestCheckAfterCleaningAPath(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	root := writeFiles(t, map[string]string{"a/a.go": "package a\n\nvar A = 41\n", "b/b.go": "package b\n\nvar B = 41\n"})
	lint := func() {
		t.Helper()

		if issues, err := New(magicNumbersConfig(true), Options{}).ProcessPath(root); err != nil || len(issues) != 2 {
			t.Fatalf("got %v, %v, want two issues", issues, err)
		}
	}
	cached := func() (keys []string) {
		l := New(magicNumbersConfig(true), Options{})
		l.main.cache.open()

		for _, entry := range l.main.cache.entries {
			keys = append(keys, filepath.Base(entry.key))
		}

		return keys
	}

	lint()

	dir, err := CacheDir()
	if err != nil {
		t.Fatal(err)
	}

	cleanCache(t, dir, []string{filepath.Join(root, "a")}, false)

	if got := cached(); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("the cache has %v, want only b", got)
	}

	lint()

	if got := cached(); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("the cache has %v, want both", got)
	}
}

func TestCacheDirIsAbsolute(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", ".serenity-cache")

	dir, err := CacheDir()
	if err != nil || !filepath.IsAbs(dir) || filepath.Base(dir) != ".serenity-cache" {
		t.Fatalf("got %q, %v", dir, err)
	}
}

// One file that cannot be read must not stop the commands: removing it does not take reading it.
func TestCacheWithFilesThatCannotBeRead(t *testing.T) {
	dir := writeFiles(t, map[string]string{"db/theirs": "x"})
	locked := filepath.Join(dir, hashName("a")+".idx")

	writeIndex(t, locked, "/p")
	writeIndex(t, filepath.Join(dir, hashName("b")+".idx"), "/p")

	for path, mode := range map[string]os.FileMode{locked: 0, filepath.Join(dir, "db"): 0} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}

	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "db"), 0o755) })

	if _, err := os.ReadFile(locked); err == nil {
		t.Skip("permissions do not apply here")
	}

	info, err := ReadCacheInfo(dir)
	if err != nil || info.Indexes != 1 || info.OutdatedFiles != 1 {
		t.Fatalf("got %+v, %v", info, err)
	}

	cleanCache(t, dir, nil, false)

	if _, err := os.Lstat(locked); !os.IsNotExist(err) {
		t.Fatalf("the locked file is still there: %v", err)
	}
}

// The cache has the path without links here, and the directory asked for is gone.
func TestCleanCacheFindsAMissingDirectoryBehindALink(t *testing.T) {
	work := t.TempDir()

	target, err := filepath.EvalSymlinks(work)
	if err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(work, link); err != nil {
		t.Skip(err)
	}

	dir := t.TempDir()
	writeIndex(t, filepath.Join(dir, hashName("a")+".idx"), filepath.Join(target, "gone", "pkg"))

	if removed := cleanCache(t, dir, []string{filepath.Join(link, "gone")}, false); removed.Packages != 1 {
		t.Fatalf("got %+v", removed)
	}
}

// Whatever a damaged index says, the commands do not crash, do not touch it for a path, and
// remove it when everything goes.
func TestCacheWithADamagedIndex(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, hashName("a")+".idx")
	writeIndex(t, path, "/p/a", "/p/b", "/q")

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	for i := range data {
		for _, bit := range []byte{0x01, 0x80, 0xff} {
			damaged := slices.Clone(data)
			damaged[i] ^= bit

			if err := os.WriteFile(path, damaged, 0o600); err != nil {
				t.Fatal(err)
			}

			info, err := ReadCacheInfo(dir)
			if err != nil || info.Bytes != int64(len(data)) {
				t.Fatalf("byte %d: %+v, %v", i, info, err)
			}

			_, _, valid := readCacheIndex(path)
			removed := cleanCache(t, dir, []string{"/p"}, false)

			if !valid && (removed.Packages != 0 || len(removed.NotCached) != 1) {
				t.Fatalf("byte %d ^ %#x: got %+v from an index that a run rejects", i, bit, removed)
			}

			if _, _, ok := readCacheIndex(path); valid && !ok && removed.Packages < info.Packages {
				t.Fatalf("byte %d ^ %#x: the index is damaged after removing %+v", i, bit, removed)
			}

			if after := cleanCache(t, dir, nil, false); after.Bytes != info.Bytes-removed.Bytes {
				t.Fatalf("byte %d: removed %+v and then %+v, of %+v", i, removed, after, info)
			}

			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// A run finds a package by binary search, so an index out of order would never answer for some
// of them, and would keep growing.
func TestReadCacheIndexRejectsKeysOutOfOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index")

	for _, keys := range [][]string{{"/b", "/a"}, {"/a", "/a"}} {
		entries := []cacheEntry{{key: keys[0], body: []byte("x")}, {key: keys[1], body: []byte("y")}}
		if err := writeCacheIndex(path, "build", entries); err != nil {
			t.Fatal(err)
		}

		if _, _, ok := readCacheIndex(path); ok {
			t.Fatalf("accepted %v", keys)
		}
	}
}
