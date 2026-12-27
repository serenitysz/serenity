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
		path, err := cmd.Flags().GetString("config")
		if err != nil {
			return exception.InternalError("could not read --config: %w", err)
		}

		tellsNews = true

		return status.Print(path)
	},
}

func init() {
	rootCmd.AddCommand(statusCmd)
}
