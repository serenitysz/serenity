package update

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
)

const releasesURL = "https://" + module + "/releases"

// describe prints links to the page of a release, its commit and what changed since this binary.
func describe(ctx context.Context, s render.Screen, to string) {
	fmt.Fprintln(s)
	s.Detail("release", "v"+to, releasesURL+"/tag/v"+to, "")

	if c, ok := releaseCommit(ctx, to); ok {
		date := c.Commit.Committer.Date.Format(time.DateOnly)
		s.Detail("commit", version.ShortCommit(c.SHA), "https://"+module+"/commit/"+c.SHA, " • "+date)
	}

	// A version between releases, such as those of go install @main, has no tag to compare with.
	if !strings.Contains(version.Version, "-") {
		older, newer := version.Version, to
		if compareVersions(older, newer) > 0 {
			older, newer = newer, older
		}

		changes := "v" + older + "...v" + newer
		s.Detail("changes", changes, "https://"+module+"/compare/"+changes, "")
	}

	fmt.Fprintln(s)
}

// elsewhere is the error of a binary that update leaves alone, with how to get another version.
type elsewhere struct {
	reason string
	steps  []step
}

// step is a command, or a page when it has a URL.
type step struct{ label, text, url string }

func (e elsewhere) Error() string { return e.reason }

func (elsewhere) Unwrap() error { return exception.ErrCommand }

// WriteCLI prints the error in its own way, and not as the other ones.
func (e elsewhere) WriteCLI(w io.Writer, _ bool) {
	s := render.ScreenOn(w, w)

	fmt.Fprintf(s, "%s\n\n", e.reason)

	for _, step := range e.steps {
		if step.url == "" {
			s.Command(step.label, step.text)
		} else {
			s.Detail(step.label, step.text, step.url, "")
		}
	}
}

// fromSourceError says how to get a release in the place of a binary that was built from source.
var fromSourceError = elsewhere{"It has no version to update. To use a release instead:", []step{
	{label: "go", text: fromGoInstall.command("")},
	{"archive", strings.TrimPrefix(releasesURL, "https://"), releasesURL},
}}

func managedError(kind installKind, wanted, to string) error {
	if kind == fromHomebrew && wanted != "" {
		return elsewhere{"Homebrew only has the latest version. To use this one:", []step{
			{label: "go", text: fromGoInstall.command(to)}, {"archive", "v" + to, releasesURL + "/tag/v" + to},
		}}
	}

	if wanted == "" {
		to = ""
	}

	owner := "The go command"
	if kind == fromHomebrew {
		owner = "Homebrew"
	}

	return elsewhere{owner + " installed this Serenity, so it has to replace it:", []step{
		{label: "run", text: kind.command(to)},
	}}
}
