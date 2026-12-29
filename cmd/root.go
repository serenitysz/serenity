package cmd

import (
	"os"

	"github.com/serenitysz/serenity/internal/cmds/check"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/update"
	"github.com/serenitysz/serenity/internal/version"
	"github.com/spf13/cobra"
)

// started is set once the command line is known to be valid and its command runs.
var started bool

// tellsNews is set by the commands that end with a notice when there is a newer version.
var tellsNews bool

var rootCmd = &cobra.Command{
	SilenceUsage:  true,
	SilenceErrors: true,
	Version:       version.Version,
	Use:           "serenity <command> [flags]",
	Short:         "An aggressive, no-noise and ultra fast Go linter",
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		if err := refuseEmpty(cmd, args); err != nil {
			return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
		}

		noColor, err := cmd.Flags().GetBool("no-color")
		if err != nil {
			return exception.InternalError("could not read --no-color: %w", err)
		}

		render.SetNoColor(noColor)

		started = true

		return nil
	},
}

func Exec() {
	rootCmd.SetOut(render.Stdout)

	cmd, err := rootCmd.ExecuteC()
	if err != nil && !started {
		err = usageError(cmd, err)
		check.WriteUsageError(os.Stdout, formatValues(os.Args[1:]), err)
	}

	if lost := render.Lost(); err == nil && lost != nil {
		err = exception.CommandError("could not write the output: %w", lost)
	}

	noColor, _ := rootCmd.PersistentFlags().GetBool("no-color")

	exception.Write(os.Stderr, err, noColor)

	if tellsNews {
		update.Notify()
	}

	os.Exit(exception.ExitCode(err))
}

func init() {
	rootCmd.PersistentFlags().Bool("no-color", false, "Remove color from the output")
	rootCmd.PersistentFlags().Bool("verbose", false, "Print long lists of migrate in full")
	rootCmd.PersistentFlags().StringP("config", "c", "",
		"Config `file` for all the code (default the closest one to each file)")
	rootCmd.Flags().BoolP("version", "v", false, "Print the version")
}
