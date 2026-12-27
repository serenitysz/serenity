package cmd

import (
	"os"
	"strings"

	"github.com/serenitysz/serenity/internal/cmds/config"
	"github.com/spf13/cobra"
)

func newConfigCmd() *cobra.Command {
	var opts config.Options

	cmd := &cobra.Command{
		Use:   "config [file]",
		Short: "Show the config that applies, and where each part comes from",
		Long: `Show every setting and rule that applies, with the line of the config file that sets it, or the
preset that has it.

With a Go file it shows the rules of that file, with the overrides that cover it, or why it is
not checked.`,
		Example: `  serenity config
  serenity config internal/api/handler.go
  serenity config -f json                 # a serenity.json that says the same`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.ConfigPath, _ = cmd.Flags().GetString("config")

			return config.Run(os.Stdout, strings.Join(args, ""), opts) // one at most
		},
	}

	cmd.Flags().StringVarP(&opts.Format, "format", "f", "pretty", formatUsage)

	return cmd
}

func init() {
	rootCmd.AddCommand(newConfigCmd())
}
