package update

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
)

const releasesURL = "https://" + module + "/releases"

// shortHash is how many digits of a commit are shown, as git does.
const shortHash = 7

func releaseURL(v string) string { return releasesURL + "/tag/v" + v }

// paint is render.Paint for stdout, which can be a file when stderr is a terminal.
func paint(text, color string) string {
	return render.Paint(text, color, !render.IsTerminal(os.Stdout) && os.Getenv("FORCE_COLOR") == "")
}

func done(format string, args ...any) {
	fmt.Printf("%s %s\n", paint("done ", render.Green), fmt.Sprintf(format, args...))
}

// describe prints links to the page of a release, its commit and what changed since this binary.
func describe(ctx context.Context, to string) {
	fmt.Println()

	c, ok := releaseCommit(ctx, to)
	if ok {
		detail("release", "v"+to, releaseURL(to), c.Commit.Committer.Date.Format(time.DateOnly))
		detail("commit", c.SHA[:shortHash], "https://"+module+"/commit/"+c.SHA, "")
	} else {
		detail("release", "v"+to, releaseURL(to), "")
	}

	// A version between releases, such as those of go install @main, has no tag to compare with.
	if !strings.Contains(version.Version, "-") {
		older, newer := version.Version, to
		if compareVersions(older, newer) > 0 {
			older, newer = newer, older
		}

		changes := "v" + older + "...v" + newer
		detail("changes", changes, "https://"+module+"/compare/"+changes, "")
	}

	fmt.Println()
}

// detail prints a line of describe: a label, and a link with a note after it.
func detail(label, text, url, note string) {
	if note != "" {
		note = paint(" • "+note, render.Gray)
	}

	link := paint(render.Link(os.Stdout, text, url), render.Blue)
	fmt.Printf("  %s %s%s\n", paint(fmt.Sprintf("%-8s", label), render.Gray), link, note)
}
