package e2e

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// releases starts a server that has some versions of serenity, the latest one first, and gives the script a
// serenity of its own to replace, bin/serenity. The archive of a version called damaged is not the one that
// its checksum is for.
func (s *script) releases(tags []string) {
	s.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tag := path.Base(path.Dir(r.URL.Path))
		archive := "serenity_" + runtime.GOOS + "_" + runtime.GOARCH

		switch file := path.Base(r.URL.Path); {
		case file == "latest" && len(tags) == 0:
			http.Redirect(w, r, releaseSite+"/releases", http.StatusFound)
		case file == "latest":
			http.Redirect(w, r, releaseSite+"/releases/tag/"+tags[0], http.StatusFound)
		case file == "releases":
		case r.URL.Host != strings.TrimPrefix(releaseSite, "http://"):
			fmt.Fprintf(w, `{"sha":"%040d","commit":{"committer":{"date":"2026-01-02T03:04:05Z"}}}`, 7)
		case !strings.Contains(strings.Join(tags, " ")+" ", tag+" "):
			http.NotFound(w, r)
		case file == "checksums.txt":
			damage := map[bool]string{true: " "}[strings.HasSuffix(tag, "damaged")]
			fmt.Fprintf(w, "%x  %s.tar.gz\n%[1]x  %[2]s.zip\n", sha256.Sum256([]byte(packed(tag)+damage)), archive)
		case strings.HasPrefix(file, archive+"."):
			io.WriteString(w, packed(tag))
		default:
			http.NotFound(w, r)
		}
	}))
	s.Cleanup(server.Close)

	s.env = append(s.env, "HTTP_PROXY="+server.URL)
	s.binary = s.path("bin/serenity" + exe())

	s.try(os.MkdirAll(filepath.Dir(s.binary), 0o755))
	s.try(os.Link(serenity, s.binary))
}

// packed returns the archive of a version, whose binary is a text with its name.
func packed(tag string) string {
	var b bytes.Buffer

	text := "serenity " + tag + "\n"

	if runtime.GOOS == "windows" {
		files := zip.NewWriter(&b)
		file, _ := files.Create("serenity.exe")
		io.WriteString(file, text)
		files.Close()

		return b.String()
	}

	zipped := gzip.NewWriter(&b)
	files := tar.NewWriter(zipped)
	files.WriteHeader(&tar.Header{Name: "serenity", Typeflag: tar.TypeReg, Mode: 0o755, Size: int64(len(text))})
	io.WriteString(files, text)
	files.Close()
	zipped.Close()

	return b.String()
}
