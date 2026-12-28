package cmd

import (
	"os"

	"github.com/serenitysz/serenity/internal/cmds/explain"
	"github.com/spf13/cobra"
)

func newExplainCmd() *cobra.Command {
	var format string

	cmd := &cobra.Command{
		Use:   "explain [rule...]",
		Short: "Say what a rule does, how to set it and how to ignore it",
		Long: `Say what a rule does, which presets have it, what its fixes need, and how to set and ignore it.

Without a rule it lists all of them. One of Revive or golangci-lint stands for the same one here.`,
		Example: `  serenity explain
  serenity explain max-params
  serenity explain argument-limit
  serenity explain -f json      # everything about every rule, for scripts and agents`,
		RunE: func(cmd *cobra.Command, args []string) error { return explain.Run(os.Stdout, args, format) },
	}

	cmd.Flags().StringVarP(&format, "format", "f", "pretty", formatUsage)

	return cmd
}

func init() {
	rootCmd.AddCommand(newExplainCmd())
}
