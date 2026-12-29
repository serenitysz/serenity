package cmd

import (
	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/render"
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
		Run:     func(*cobra.Command, []string) { _, _ = render.Stdout.Write(config.Schema()) },
	}
}

func init() {
	rootCmd.AddCommand(newSchemaCmd())
}
