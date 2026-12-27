package cmd

import (
	"github.com/serenitysz/serenity/internal/cmds/status"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show the version, the platform and whether the config is valid",
	RunE: func(cmd *cobra.Command, args []string) error {
		noColor, err := cmd.Flags().GetBool("no-color")

		if err != nil {
			return exception.InternalError("could not read --no-color: %w", err)
		}

		path, err := cmd.Flags().GetString("config")
		if err != nil {
			return exception.InternalError("could not read --config: %w", err)
		}

		tellsNews = true

		return status.Print(path, noColor)
	},
}

func init() {
	rootCmd.AddCommand(statusCmd)
}
