package cmd

import (
	"os"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/spf13/cobra"
)

func newSchemaCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "schema",
		Short:   "Print the JSON Schema of the config",
		GroupID: configGroup,
		Long: `Print the JSON Schema of the config that this version reads. Editors complete and check a config
with the schema that its $schema names, so it is only needed where that URL cannot be reached.`,
		Example: "  serenity schema > schema.json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := os.Stdout.Write(config.Schema()); err != nil {
				return exception.InternalError("could not write the schema: %w", err)
			}

			return nil
		},
	}
}

func init() {
	rootCmd.AddCommand(newSchemaCmd())
}
