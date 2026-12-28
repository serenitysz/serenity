package cmd

import (
	"os"

	"github.com/serenitysz/serenity/internal/cmds/suppressions"
	"github.com/serenitysz/serenity/internal/gcpolicy"
	"github.com/spf13/cobra"
)

func newSuppressionsCmd() *cobra.Command {
	var opts suppressions.Options

	cmd := &cobra.Command{
		Use:     "suppressions [path...]",
		Short:   "List the comments that hide issues",
		GroupID: codeGroup,
		Long: `List every @serenity-ignore comment: where it is, the rule, what it covers and the reason.

It looks at the files that serenity check would, and runs no rule. Comments with a mistake,
without a reason or that cover nothing are issues in serenity check.

What a comment covers:

  line   the line of the comment
  block  the declaration or statement below the comment
  range  from @serenity-ignore-start to @serenity-ignore-end
  file   the whole file`,
		Example: `  serenity suppressions
  serenity suppressions ./internal/...
  serenity suppressions --rule no-magic-numbers
  serenity suppressions -f json  # for scripts and agents`,
		RunE: func(cmd *cobra.Command, args []string) error {
			gcpolicy.Tune()

			opts.ConfigPath, _ = cmd.Flags().GetString("config")

			return suppressions.Run(os.Stdout, args, opts)
		},
	}

	cmd.Flags().StringVarP(&opts.Format, "format", "f", "pretty", formatUsage)
	cmd.Flags().StringSliceVar(&opts.Rules, "rule", nil, "Only those of this `rule`. Can be repeated")

	return cmd
}

func init() {
	rootCmd.AddCommand(newSuppressionsCmd())
}
