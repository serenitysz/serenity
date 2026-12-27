package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

// serveReleases makes a site with the files of version 0.2.0, whose latest release has the tag
// given, or none with "". Tests that use it cannot run in parallel.
func serveReleases(t *testing.T, latest string, files map[string][]byte) {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		to := "/releases"
		if latest != "" {
			to += "/tag/" + latest
		}

		http.Redirect(w, r, to, http.StatusFound)
	})
	mux.HandleFunc("/moved/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/latest", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/releases", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("/releases/download/v0.2.0/", func(w http.ResponseWriter, r *http.Request) {
		data, ok := files[strings.TrimPrefix(r.URL.Path, "/releases/download/v0.2.0/")]
		if !ok {
			http.NotFound(w, r)
			return
		}

		_, _ = w.Write(data)
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	old := site
	site = server.URL
	t.Cleanup(func() { site = old })
}

func tarArchive(t *testing.T, files ...string) []byte {
	t.Helper()

	var buf bytes.Buffer

	zipped := gzip.NewWriter(&buf)
	archive := tar.NewWriter(zipped)

	for _, name := range files {
		content := []byte("content of " + name)
		header := &tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}

		err := archive.WriteHeader(header)
		if err == nil {
			_, err = archive.Write(content)
		}

		if err != nil {
			t.Fatal(err)
		}
	}

	if err := errors.Join(archive.Close(), zipped.Close()); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func zipArchive(t *testing.T, files ...string) []byte {
	t.Helper()

	var buf bytes.Buffer

	archive := zip.NewWriter(&buf)

	for _, name := range files {
		file, err := archive.Create(name)
		if err == nil {
			_, err = file.Write([]byte("content of " + name))
		}

		if err != nil {
			t.Fatal(err)
		}
	}

	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func sums(files map[string][]byte) []byte {
	var buf bytes.Buffer
	for name, data := range files {
		fmt.Fprintf(&buf, "%x  %s\n", sha256.Sum256(data), name)
	}

	return buf.Bytes()
}

func TestLatestRelease(t *testing.T) {
	for tag, want := range map[string]string{"v0.2.0": "0.2.0", "v1.0.0-rc.1": "1.0.0-rc.1", "": "none", "nightly": "error"} {
		serveReleases(t, tag, nil)

		got, ok, err := latestRelease(t.Context())

		switch {
		case err != nil:
			if want != "error" {
				t.Errorf("tag %q: %v", tag, err)
			}
		case !ok:
			if want != "none" {
				t.Errorf("tag %q: found none", tag)
			}
		case got.String() != want:
			t.Errorf("tag %q: got %s, want %s", tag, got, want)
		}
	}

	serveReleases(t, "v0.2.0", nil)

	site += "/moved"
	if got, ok, err := latestRelease(t.Context()); err != nil || !ok || got.String() != "0.2.0" {
		t.Errorf("of a repository that moved: got %s, %v, %v", got, ok, err)
	}

	site += "/nothing"
	if _, _, err := latestRelease(t.Context()); !errors.Is(err, errNotFound) {
		t.Errorf("of a site without releases: got %v", err)
	}
}

func TestDownload(t *testing.T) {
	name := archiveName(runtime.GOOS, runtime.GOARCH)
	archive := tarArchive(t, "README.md", "serenity")
	binary := "content of serenity"

	if runtime.GOOS == "windows" {
		archive = zipArchive(t, "README.md", "serenity.exe")
		binary += ".exe"
	}

	tampered := bytes.Clone(archive)
	tampered[len(tampered)/2] ^= 1

	good := sums(map[string][]byte{name: archive, "other.tar.gz": nil})

	for title, tt := range map[string]struct {
		version string
		files   map[string][]byte
		err     string
	}{
		"good":                    {"0.2.0", map[string][]byte{"checksums.txt": good, name: archive}, ""},
		"a tampered archive":      {"0.2.0", map[string][]byte{"checksums.txt": good, name: tampered}, "does not have the checksum"},
		"an archive cut short":    {"0.2.0", map[string][]byte{"checksums.txt": good, name: archive[:9]}, "does not have the checksum"},
		"no archive":              {"0.2.0", map[string][]byte{"checksums.txt": good}, "not found"},
		"no checksums":            {"0.2.0", map[string][]byte{name: archive}, "not found"},
		"no checksum of the file": {"0.2.0", map[string][]byte{"checksums.txt": sums(nil), name: archive}, "has no " + name},
		"a version without files": {"0.3.0", nil, "not found"},
	} {
		serveReleases(t, "v0.2.0", tt.files)

		v, _ := parseVersion(tt.version)
		got, err := download(t.Context(), v)

		switch {
		case tt.err == "":
			if err != nil || string(got) != binary {
				t.Errorf("%s: got %q, %v", title, got, err)
			}
		case err == nil || !strings.Contains(err.Error(), tt.err):
			t.Errorf("%s: got error %v, want %q", title, err, tt.err)
		}
	}
}

func TestExtract(t *testing.T) {
	t.Parallel()

	for title, tt := range map[string]struct {
		name string
		data []byte
		want string
	}{
		"tar":                {"a.tar.gz", tarArchive(t, "LICENSE", "serenity"), "content of serenity"},
		"tar in a directory": {"a.tar.gz", tarArchive(t, "serenity_linux/serenity"), "content of serenity_linux/serenity"},
		"zip":                {"a.zip", zipArchive(t, "LICENSE", "serenity.exe"), "content of serenity.exe"},
		"tar without it":     {"a.tar.gz", tarArchive(t, "LICENSE"), ""},
		"zip without it":     {"a.zip", zipArchive(t, "LICENSE"), ""},
		"not a tar":          {"a.tar.gz", []byte("text"), ""},
		"not a zip":          {"a.zip", []byte("text"), ""},
	} {
		got, err := extract(tt.data, tt.name)
		if string(got) != tt.want || (err == nil) != (tt.want != "") {
			t.Errorf("%s: got %q, %v", title, got, err)
		}
	}
}

func TestChecksum(t *testing.T) {
	t.Parallel()

	const list = "AB12  serenity_linux_amd64.tar.gz\ncd34 *serenity_windows_amd64.zip\r\nef56  x serenity_darwin_arm64.tar.gz\n"

	for name, want := range map[string]string{
		"serenity_linux_amd64.tar.gz":  "ab12",
		"serenity_windows_amd64.zip":   "cd34",
		"serenity_darwin_arm64.tar.gz": "",
		"serenity_linux_amd64":         "",
	} {
		if got, ok := checksum([]byte(list), name); got != want || ok != (want != "") {
			t.Errorf("%s: got %q, %v", name, got, ok)
		}
	}
}
