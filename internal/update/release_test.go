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
	"time"
)

const testCommit = "0566c06f7f839692352a14e7146f2e0ef8160415"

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
	mux.HandleFunc("/api/commits/v0.2.0", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"sha":"` + testCommit + `","commit":{"committer":{"date":"2026-12-26T19:35:14Z"}}}`))
	})
	mux.HandleFunc("/api/commits/v0.3.0", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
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

	oldSite, oldAPI := site, api
	site, api = server.URL, server.URL+"/api"
	t.Cleanup(func() { site, api = oldSite, oldAPI })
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
	for tag, want := range map[string]string{"v0.2.0": "0.2.0", "v1.0.0-rc.1": "1.0.0-rc.1", "": ""} {
		serveReleases(t, tag, nil)

		if got, err := latestRelease(t.Context()); err != nil || got != want {
			t.Errorf("tag %q: got %q, %v, want %q", tag, got, err, want)
		}
	}

	serveReleases(t, "nightly", nil)

	if got, err := latestRelease(t.Context()); err == nil {
		t.Errorf("a tag that is not a version: got %q", got)
	}

	serveReleases(t, "v0.2.0", nil)

	site += "/moved"
	if got, err := latestRelease(t.Context()); err != nil || got != "0.2.0" {
		t.Errorf("of a repository that moved: got %q, %v", got, err)
	}

	site += "/nothing"
	if _, err := latestRelease(t.Context()); !errors.Is(err, errNotFound) {
		t.Errorf("of a site without releases: got %v", err)
	}
}

func TestDownload(t *testing.T) {
	name := "serenity_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz"
	archive := tarArchive(t, "README.md", "serenity")
	binary := "content of serenity"

	if runtime.GOOS == "windows" {
		name = strings.Replace(name, ".tar.gz", ".zip", 1)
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
		"no checksum of the file": {"0.2.0", map[string][]byte{"checksums.txt": sums(nil), name: archive}, "does not have the checksum"},
		"a version without files": {"0.3.0", nil, "not found"},
	} {
		serveReleases(t, "v0.2.0", tt.files)

		got, err := download(t.Context(), tt.version)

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
		open func([]byte) ([]byte, error)
		data []byte
		want string
	}{
		"tar":                {tarBinary, tarArchive(t, "LICENSE", "serenity"), "content of serenity"},
		"tar in a directory": {tarBinary, tarArchive(t, "serenity_linux/serenity"), "content of serenity_linux/serenity"},
		"zip":                {zipBinary, zipArchive(t, "LICENSE", "serenity.exe"), "content of serenity.exe"},
		"tar without it":     {tarBinary, tarArchive(t, "LICENSE"), ""},
		"zip without it":     {zipBinary, zipArchive(t, "LICENSE"), ""},
		"not a tar":          {tarBinary, []byte("text"), ""},
		"not a zip":          {zipBinary, []byte("text"), ""},
	} {
		got, err := tt.open(tt.data)
		if string(got) != tt.want || (err == nil) != (tt.want != "") {
			t.Errorf("%s: got %q, %v", title, got, err)
		}
	}
}

func TestReleaseCommit(t *testing.T) {
	serveReleases(t, "v0.2.0", nil)

	c, ok := releaseCommit(t.Context(), "0.2.0")
	if !ok || c.SHA != testCommit || c.Commit.Committer.Date.Format(time.DateOnly) != "2026-12-26" {
		t.Errorf("got %+v, %v", c, ok)
	}

	for _, version := range []string{"0.3.0", "9.9.9"} {
		if c, ok := releaseCommit(t.Context(), version); ok {
			t.Errorf("%s: got %+v", version, c)
		}
	}
}
