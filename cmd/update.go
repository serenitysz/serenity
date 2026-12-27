package cmd

import (
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/update"
	"github.com/spf13/cobra"
)

func newUpdateCmd() *cobra.Command {
	var check, refresh bool

	cmd := &cobra.Command{
		Use:   "update [version]",
		Short: "Replace serenity with its latest version, or with another one",
		Long: `Replace the running binary with the latest release, or with the version given, which can be
older. The archive must have the checksum that the release publishes.

A serenity that Homebrew or the go command installed is not replaced: update prints the
command that does it.`,
		Example: `  serenity update          # the latest version
  serenity update v0.3.1   # that version
  serenity update --check  # only tell whether there is a newer one`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case refresh:
				return update.Refresh(cmd.Context())
			case check && len(args) > 0:
				return exception.WithHint(
					exception.CommandError("--check looks for the latest version, so it takes none"),
					"run serenity update "+args[0]+" to install that one",
				)
			case check:
				return update.Check(cmd.Context())
			case len(args) > 0:
				return update.Install(cmd.Context(), args[0])
			}

			return update.Install(cmd.Context(), "")
		},
	}

	cmd.Flags().BoolVar(&check, "check", false, "Only tell whether there is a newer version, and how to install it")
	cmd.Flags().BoolVar(&refresh, "refresh", false, "Keep the latest version for the notice of later runs")
	_ = cmd.Flags().MarkHidden("refresh")

	return cmd
}

func init() {
	rootCmd.AddCommand(newUpdateCmd())
}
