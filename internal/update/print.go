package update

import (
	"context"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
)

const releasesURL = "https://" + module + "/releases"

// shortHash is how many digits of a commit are shown, as git does.
const shortHash = 7

// screen prints to a stream with colors and links, if it is a terminal that shows them.
type screen struct{ *os.File }

var stdout = screen{os.Stdout}

func (s screen) paint(text, color string) string {
	return render.Paint(text, color, !render.IsTerminal(s.File) && os.Getenv("FORCE_COLOR") == "")
}

// title prints what a message is about: this Serenity, and more about it.
func (s screen) title(about ...any) {
	fmt.Fprintln(s, append([]any{s.paint("Serenity", render.Bold)}, about...)...)
}

func (s screen) done(format string, args ...any) {
	fmt.Fprintf(s, "%s %s\n", s.paint("done ", render.Green), fmt.Sprintf(format, args...))
}

// detail prints a label with a link and a note, or with a command when there is no URL.
func (s screen) detail(label, text, url, note string) {
	if url == "" {
		text = s.paint(text, render.Bold)
	} else {
		text = s.paint(render.Link(s.File, text, url), render.Blue)
	}

	fmt.Fprintf(s, "  %s %s%s\n", s.paint(fmt.Sprintf("%-8s", label), render.Gray), text, s.paint(note, render.Gray))
}

// describe prints links to the page of a release, its commit and what changed since this binary.
func (s screen) describe(ctx context.Context, to string) {
	fmt.Fprintln(s)
	s.detail("release", "v"+to, releasesURL+"/tag/v"+to, "")

	if c, ok := releaseCommit(ctx, to); ok {
		date := c.Commit.Committer.Date.Format(time.DateOnly)
		s.detail("commit", c.SHA[:shortHash], "https://"+module+"/commit/"+c.SHA, " • "+date)
	}

	// A version between releases, such as those of go install @main, has no tag to compare with.
	if !strings.Contains(version.Version, "-") {
		older, newer := version.Version, to
		if compareVersions(older, newer) > 0 {
			older, newer = newer, older
		}

		changes := "v" + older + "...v" + newer
		s.detail("changes", changes, "https://"+module+"/compare/"+changes, "")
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
	s := stdout
	if f, ok := w.(*os.File); ok {
		s = screen{f}
	}

	fmt.Fprintf(s, "%s\n\n", e.reason)

	for _, step := range e.steps {
		s.detail(step.label, step.text, step.url, "")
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

// builtAt says which commit this binary was built from source at, when it is known.
func builtAt() (at string) {
	info, _ := debug.ReadBuildInfo()
	if info == nil {
		return ""
	}

	// The revision comes before whether it was modified.
	for _, s := range info.Settings {
		switch {
		case s.Key == "vcs.revision":
			at = " at " + s.Value[:min(shortHash, len(s.Value))]
		case s.Key == "vcs.modified" && s.Value == "true":
			at += ", with changes"
		}
	}

	return at
}
