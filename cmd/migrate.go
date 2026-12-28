package cmd

import (
	"os"
	"strings"

	"github.com/serenitysz/serenity/internal/cmds/migrate"
	"github.com/serenitysz/serenity/internal/gcpolicy"
	"github.com/spf13/cobra"
)

func newMigrateCmd() *cobra.Command {
	var opts migrate.Options

	cmd := &cobra.Command{
		Use:   "migrate [revive|golangci]",
		Short: "Create a config from the one of Revive or golangci-lint",
		Long: `Create a config that turns on what the one of Revive or golangci-lint does, with the same limits
and for the same files, and say what is not the same here. The other config stays as it is.

The config to read is the one in this folder, or in the closest one above it of the repository.
With a linter and no config, it is what that linter does without one.

With --comments, those that hide an issue from the other linter, such as //nolint, hide the same one
here. A name that has no rule here stays in its comment. If there is a serenity.json already, only
the comments change.`,
		Example: `  serenity migrate
  serenity migrate --dry-run               # only say what it would do
  serenity migrate golangci --path ci/lint.yml
  serenity migrate --preset recommended    # and the rules that most projects want
  serenity migrate --comments              # and the comments, right away or later on`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				opts.Linter = args[0]
			}

			if opts.Output == "" { // the config that the other commands read
				opts.Output, _ = cmd.Flags().GetString("config")
			}

			opts.Verbose, _ = cmd.Flags().GetBool("verbose")
			opts.Again = strings.Join(append([]string{"serenity"}, os.Args[1:]...), " ")

			gcpolicy.Tune()

			return migrate.Run(os.Stdout, os.Stderr, opts)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&opts.Path, "path", "", "Config to read, instead of the one that a search finds")
	flags.StringVarP(&opts.Output, "output", "o", "", "File to create, or - to print it (default serenity.json)")
	flags.StringVar(&opts.Preset, "preset", "none", "Rules to add the migrated ones to: none, recommended or strict")
	flags.BoolVar(&opts.Similar, "similar", false, "Also turn on the rules that are only similar")
	flags.BoolVar(&opts.Comments, "comments", false, "Also replace the comments that hide issues, like //nolint")
	flags.BoolVar(&opts.Force, "force", false, "Overwrite the file if there is one")
	flags.BoolVar(&opts.DryRun, "dry-run", false, "Only say what it would do")
	flags.StringVarP(&opts.Format, "format", "f", "pretty", formatUsage)

	return cmd
}

func init() {
	rootCmd.AddCommand(newMigrateCmd())
}
