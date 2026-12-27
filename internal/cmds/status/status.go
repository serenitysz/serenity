// Package status implements the serenity status command.
package status

import (
	"fmt"
	"os"
	"runtime"

	"github.com/serenitysz/serenity/internal/cmds/check"
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/version"
)

// Print writes the version, the platform and the state of the config to stdout. path is the
// config to look at, or "" for the one that a check would find. An invalid config is an error,
// after the report.
func Print(path string) error {
	path, err := check.FindConfig(path)
	if err != nil {
		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	s := render.Stdout
	s.Title(version.Version, s.Paint("• "+version.BuiltAt(), render.Gray))
	fmt.Fprintln(s)
	s.Detail("system", runtime.GOOS+"/"+runtime.GOARCH, "", " • "+runtime.Version())

	if path == "" {
		s.Detail("config", "none", "", " • the recommended preset applies")
		return nil
	}

	_, invalid := config.Read(path)

	state := s.Paint("valid", render.Green)
	if invalid != nil {
		state = s.Paint("invalid", render.Red)
	}

	wd, _ := os.Getwd()
	s.Detail("config", rules.RelPath(wd, path)+s.Paint(" • ", render.Gray)+state, "", "")

	if notice := config.SchemaNotice(path, version.Published()); notice != "" {
		fmt.Fprint(s, "\n"+notice)
	}

	return invalid // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
}
