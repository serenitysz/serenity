package status

import (
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/version"
)

// Print writes the version, the platform and the state of the config to stdout. path is the
// config to look at, or "" for the one that a check would find. An invalid config is an error,
// after the report.
func Print(path string, noColor bool) error {
	if path == "" {
		found, err := config.SearchConfigPath()
		if err != nil {
			return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
		}

		path = found
	}

	status := "Not found, using the recommended preset"

	var invalid error

	if path != "" {
		status = "Valid"

		if _, invalid = config.Read(path); invalid != nil {
			status = "Invalid"
		}
	}

	report := fmt.Sprintf(`Serenity:
  Commit:                       %s
  Version:                      %s

Platform:
  OS:                           %s
  CPU Architecture:             %s
  GO_VERSION:                   %s

Serenity Configuration:
  Status:                       %s
  Path:                         %s
`, version.Commit, version.Version, runtime.GOOS, runtime.GOARCH, runtime.Version(),
		status, render.Paint(path, render.Purple, noColor))

	if _, err := io.WriteString(os.Stdout, report); err != nil {
		return exception.InternalError("could not write the status output: %w", err)
	}

	return invalid // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
}
