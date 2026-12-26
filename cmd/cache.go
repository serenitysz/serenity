package cmd

import (
	"os"

	"github.com/serenitysz/serenity/internal/cmds/cache"
	"github.com/spf13/cobra"
)

const cacheFormatUsage = "Output format: pretty or json"

func newCacheCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cache",
		Short: "Show or remove the results that Serenity keeps between runs",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}

	cmd.AddCommand(newCacheDirCmd(), newCacheInfoCmd(), newCacheCleanCmd())

	return cmd
}

func newCacheDirCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "dir",
		Short: "Print the cache directory",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return cache.Dir(os.Stdout) },
	}
}

func newCacheInfoCmd() *cobra.Command {
	var format string

	cmd := &cobra.Command{
		Use:   "info",
		Short: "Print the size of the cache and what it holds",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return cache.Info(os.Stdout, format) },
	}

	cmd.Flags().StringVarP(&format, "format", "f", "pretty", cacheFormatUsage)

	return cmd
}

func newCacheCleanCmd() *cobra.Command {
	var opts cache.CleanOptions

	cmd := &cobra.Command{
		Use:   "clean [path...]",
		Short: "Remove the whole cache, or the packages under some directories",
		Long: `Remove the whole cache, or only the packages at or below the given directories, which may
no longer exist. The next check of those packages analyzes them again.

Only files that Serenity wrote are removed.`,
		Example: `  serenity cache clean                  # everything
  serenity cache clean .                # the packages in this directory and below
  serenity cache clean --project ../api # the same, for another project
  serenity cache clean --dry-run        # only show what would be removed`,
		RunE: func(cmd *cobra.Command, args []string) error { return cache.Clean(os.Stdout, args, opts) },
	}

	cmd.Flags().StringArrayVar(&opts.Projects, "project", nil,
		"Directory to remove from the cache, like a path argument. Can be repeated")
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "Show what would be removed without removing it")
	cmd.Flags().StringVarP(&opts.Format, "format", "f", "pretty", cacheFormatUsage)

	return cmd
}

func init() {
	rootCmd.AddCommand(newCacheCmd())
}
