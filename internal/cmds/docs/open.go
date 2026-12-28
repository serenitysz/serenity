package docs

import (
	"os/exec"
	"runtime"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
)

const docsURL = version.DocsURL + "docs"

// Open opens the documentation in the browser, and says where it is for a machine without one.
func Open() error {
	var cmd *exec.Cmd

	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", docsURL)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", docsURL)
	default:
		cmd = exec.Command("xdg-open", docsURL)
	}

	if err := cmd.Start(); err != nil {
		return exception.WithHint(
			exception.InternalError("could not open the browser: %w", err),
			"the documentation is at "+docsURL,
		)
	}

	render.Stdout.Info("opening %s", render.Stdout.Paint(docsURL, render.Blue))

	return nil
}
