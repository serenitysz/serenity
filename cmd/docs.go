package cmd

import (
	"github.com/serenitysz/serenity/internal/cmds/docs"
	"github.com/spf13/cobra"
)

var docsCmd = &cobra.Command{
	Use:     "docs",
	Short:   "Open the documentation in the browser",
	GroupID: ownGroup,
	Args:    cobra.NoArgs,
	RunE:    func(*cobra.Command, []string) error { return docs.Open() },
}

func init() {
	rootCmd.AddCommand(docsCmd)
}
