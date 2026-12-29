package cmd

import (
	"os"

	"github.com/serenitysz/serenity/internal/cmds/cache"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/spf13/cobra"
)

const formatUsage = "Output `format`: pretty (default) or json"

func newCacheCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "cache <command>",
		Short:   "Show or remove the results of earlier runs",
		Long:    "Show or remove the results that Serenity keeps, so that the next run only looks at what changed.",
		GroupID: ownGroup,
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}

	cmd.AddCommand(newCacheDirCmd(), newCacheInfoCmd(), newCacheCleanCmd())

	return cmd
}

func newCacheDirCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "dir",
		Short: "Print the folder of the cache",
		Args:  cobra.NoArgs,
		RunE:  func(*cobra.Command, []string) error { return cache.Dir(render.Stdout) },
	}
}

func newCacheInfoCmd() *cobra.Command {
	var format string

	cmd := &cobra.Command{
		Use:   "info",
		Short: "Show how large the cache is, and what it has",
		Args:  cobra.NoArgs,
		RunE:  func(*cobra.Command, []string) error { return cache.Info(os.Stdout, format) },
	}

	cmd.Flags().StringVarP(&format, "format", "f", "pretty", formatUsage)

	return cmd
}

func newCacheCleanCmd() *cobra.Command {
	var opts cache.CleanOptions

	cmd := &cobra.Command{
		Use:   "clean [path...]",
		Short: "Remove the cache, or a part of it",
		Long: `Remove the whole cache, or only the packages in some folders and below, which may not exist any
more. The next check looks at these packages again.

Only files that Serenity wrote are removed.`,
		Example: `  serenity cache clean                   # everything
  serenity cache clean .                 # this folder
  serenity cache clean --project ../api  # another one
  serenity cache clean --dry-run         # change nothing`,
		RunE: func(_ *cobra.Command, args []string) error {
			opts.Again = typed()

			return cache.Clean(os.Stdout, args, opts)
		},
	}

	cmd.Flags().StringArrayVar(&opts.Projects, "project", nil,
		"Remove the packages of this `folder`, like a path argument does. Can be repeated")
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "Only say what it would remove")
	cmd.Flags().StringVarP(&opts.Format, "format", "f", "pretty", formatUsage)

	return cmd
}

func init() {
	rootCmd.AddCommand(newCacheCmd())
}
