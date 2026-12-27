package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"runtime"
	"strings"
	"time"
)

// site is where the releases are, and api tells about their commits. A test build can link others.
var (
	site = "https://" + module
	api  = "https://api.github.com/repos/serenitysz/serenity"
)

const (
	// checkTimeout bounds looking for the latest release, which is one small request.
	checkTimeout = 10 * time.Second
	// commitTimeout is short, since an update does not need what it is for.
	commitTimeout = 3 * time.Second
	// downloadTimeout is enough for the archive, a few megabytes, on a slow connection.
	downloadTimeout = 5 * time.Minute
)

// errNotFound is what a release or a file of it that does not exist gives.
var errNotFound = errors.New("not found")

// latestRelease returns the version of the latest release, or "" when there is none yet.
//
// It follows the link of the releases page to the latest one instead of asking the API of
// GitHub, which takes 60 requests an hour from an address, shared by everyone behind it.
func latestRelease(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	tag := ""
	client := http.Client{CheckRedirect: func(req *http.Request, _ []*http.Request) error {
		if _, after, found := strings.Cut(req.URL.Path, "/releases/tag/"); found {
			tag = after
			return http.ErrUseLastResponse
		}

		return nil
	}}

	if _, err := get(ctx, &client, site+"/releases/latest"); err != nil || tag == "" {
		return "", err
	}

	latest, ok := parseVersion(tag)
	if !ok {
		return "", fmt.Errorf("the latest release has a tag that is not a version: %q", tag)
	}

	return latest, nil
}

// commit is the one that a release was built from.
type commit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Committer struct {
			Date time.Time `json:"date"`
		} `json:"committer"`
	} `json:"commit"`
}

// releaseCommit returns the commit of a release. Only the API tells, and it takes few requests, so
// ok is false now and then.
func releaseCommit(ctx context.Context, version string) (c commit, ok bool) {
	ctx, cancel := context.WithTimeout(ctx, commitTimeout)
	defer cancel()

	data, err := get(ctx, http.DefaultClient, api+"/commits/v"+version)

	return c, err == nil && json.Unmarshal(data, &c) == nil && len(c.SHA) == hex.EncodedLen(sha1.Size)
}

func get(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("could not ask for %s: %w", url, err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach the releases: %w", err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, fmt.Errorf("%s: %w", url, errNotFound)
	case resp.StatusCode >= http.StatusBadRequest:
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("could not download %s: %w", url, err)
	}

	return data, nil
}

// download returns the binary of a release for this platform, once its archive has the checksum
// that the release publishes.
func download(ctx context.Context, version string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()

	files := site + "/releases/download/v" + version + "/"

	// The names are those of .goreleaser.yaml.
	name, open := "serenity_"+runtime.GOOS+"_"+runtime.GOARCH+".tar.gz", tarBinary
	if runtime.GOOS == "windows" {
		name, open = strings.TrimSuffix(name, ".tar.gz")+".zip", zipBinary
	}

	sums, err := get(ctx, http.DefaultClient, files+"checksums.txt")
	if err != nil {
		return nil, err
	}

	archive, err := get(ctx, http.DefaultClient, files+name)
	if err != nil {
		return nil, err
	}

	// A line has the checksum, two spaces and the name.
	line := fmt.Sprintf("%x  %s\n", sha256.Sum256(archive), name)
	if !strings.Contains("\n"+string(sums)+"\n", "\n"+line) {
		return nil, fmt.Errorf("%s does not have the checksum that the release publishes", name)
	}

	binary, err := open(archive)
	if err != nil {
		return nil, fmt.Errorf("could not read %s: %w", name, err)
	}

	return binary, nil
}

var errNoBinary = errors.New("it has no serenity in it")

func tarBinary(archive []byte) ([]byte, error) {
	unzipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("it is not a gzip file: %w", err)
	}

	for files := tar.NewReader(unzipped); ; {
		header, err := files.Next()

		switch {
		case errors.Is(err, io.EOF):
			return nil, errNoBinary
		case err != nil:
			return nil, fmt.Errorf("it is damaged: %w", err)
		case path.Base(header.Name) == "serenity" && header.Typeflag == tar.TypeReg:
			return io.ReadAll(files)
		}
	}
}

func zipBinary(archive []byte) ([]byte, error) {
	files, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, fmt.Errorf("it is not a zip file: %w", err)
	}

	for _, file := range files.File {
		if path.Base(file.Name) == "serenity.exe" {
			binary, err := file.Open()
			if err != nil {
				return nil, fmt.Errorf("it is damaged: %w", err)
			}
			defer binary.Close()

			return io.ReadAll(binary)
		}
	}

	return nil, errNoBinary
}
