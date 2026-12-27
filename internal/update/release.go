package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"runtime"
	"strings"
	"time"
)

// site is where the releases are. A test build can link another one.
var site = "https://" + module

const (
	// checkTimeout bounds looking for the latest release, which is one small request.
	checkTimeout = 10 * time.Second
	// downloadTimeout is enough for the archive, a few megabytes, on a slow connection.
	downloadTimeout = 5 * time.Minute
	// maxDownload is far more than any archive, or the binary in it, takes.
	maxDownload = 256 << 20
)

// errNotFound is what a release or a file of it that does not exist gives.
var errNotFound = errors.New("not found")

// latestRelease returns the version of the latest release. ok is false when there is none yet.
//
// It follows the link of the releases page to the latest one instead of asking the API of
// GitHub, which takes 60 requests an hour from an address, shared by everyone behind it.
func latestRelease(ctx context.Context) (latest semver, ok bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	tag := ""
	client := http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if _, after, found := strings.Cut(req.URL.Path, "/releases/tag/"); found {
			tag = after
			return http.ErrUseLastResponse
		}

		return nil
	}}

	resp, err := request(ctx, &client, http.MethodHead, site+"/releases/latest")
	if err != nil {
		return semver{}, false, err
	}
	defer resp.Body.Close()

	if tag == "" {
		return semver{}, false, nil
	}

	latest, ok = parseVersion(tag)
	if !ok {
		return semver{}, false, fmt.Errorf("the latest release has a tag that is not a version: %q", tag)
	}

	return latest, true, nil
}

func request(ctx context.Context, client *http.Client, method, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, fmt.Errorf("could not ask for %s: %w", url, err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach the releases: %w", err)
	}

	switch {
	case resp.StatusCode < http.StatusBadRequest:
		return resp, nil
	case resp.StatusCode == http.StatusNotFound:
		err = errNotFound
	default:
		err = errors.New(resp.Status)
	}

	return nil, errors.Join(fmt.Errorf("could not get %s: %w", url, err), resp.Body.Close())
}

// download returns the binary of a release for this platform, once its archive has the checksum
// that the release says.
func download(ctx context.Context, v semver) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()

	files := site + "/releases/download/v" + v.String() + "/"
	archive := archiveName(runtime.GOOS, runtime.GOARCH)

	sums, err := get(ctx, files+"checksums.txt")
	if err != nil {
		return nil, err
	}

	want, ok := checksum(sums, archive)
	if !ok {
		return nil, fmt.Errorf("release %s has no %s", v, archive)
	}

	data, err := get(ctx, files+archive)
	if err != nil {
		return nil, err
	}

	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != want {
		return nil, fmt.Errorf("%s does not have the checksum of the release: got %x, want %s", archive, got, want)
	}

	return extract(data, archive)
}

func get(ctx context.Context, url string) ([]byte, error) {
	resp, err := request(ctx, http.DefaultClient, http.MethodGet, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := readAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("could not download %s: %w", url, err)
	}

	return data, nil
}

func readAll(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxDownload+1))
	if err == nil && len(data) > maxDownload {
		err = errors.New("it is too large")
	}

	return data, err
}

// archiveName is the name that .goreleaser.yaml gives to the archive of a platform.
func archiveName(goos, goarch string) string {
	name := "serenity_" + goos + "_" + goarch
	if goos == "windows" {
		return name + ".zip"
	}

	return name + ".tar.gz"
}

// checksum returns the checksum of a file in sums, which has lines such as "ab12...  name".
func checksum(sums []byte, name string) (string, bool) {
	for line := range strings.Lines(string(sums)) {
		sum, file, _ := strings.Cut(strings.TrimSpace(line), " ")
		if strings.TrimLeft(file, " *") == name {
			return strings.ToLower(sum), true
		}
	}

	return "", false
}

// extract returns the binary in an archive.
func extract(archive []byte, name string) ([]byte, error) {
	open := tarBinary
	if strings.HasSuffix(name, ".zip") {
		open = zipBinary
	}

	binary, err := open(archive)
	if err != nil {
		return nil, fmt.Errorf("could not read %s: %w", name, err)
	}

	data, err := readAll(binary)
	if err != nil {
		return nil, fmt.Errorf("could not read the binary in %s: %w", name, err)
	}

	return data, nil
}

func tarBinary(archive []byte) (io.Reader, error) {
	unzipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("it is not a gzip file: %w", err)
	}

	files := tar.NewReader(unzipped)

	for {
		header, err := files.Next()
		if errors.Is(err, io.EOF) {
			return nil, errNoBinary
		}

		if err != nil {
			return nil, fmt.Errorf("it is damaged: %w", err)
		}

		if header.Typeflag == tar.TypeReg && isBinary(header.Name) {
			return files, nil
		}
	}
}

func zipBinary(archive []byte) (io.Reader, error) {
	files, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, fmt.Errorf("it is not a zip file: %w", err)
	}

	for _, file := range files.File {
		if file.Mode()&fs.ModeType == 0 && isBinary(file.Name) {
			return file.Open()
		}
	}

	return nil, errNoBinary
}

var errNoBinary = errors.New("it has no serenity in it")

func isBinary(name string) bool {
	base := path.Base(name)
	return base == "serenity" || base == "serenity.exe"
}
