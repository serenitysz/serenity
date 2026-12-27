package cmd

import (
	"runtime"

	"github.com/serenitysz/serenity/internal/cmds/check"
	"github.com/serenitysz/serenity/internal/gcpolicy"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func NewCheckCmd() *cobra.Command {
	opts := &check.CheckOptions{}

	var threads uint16

	cmd := &cobra.Command{
		Use:   "check [path...]",
		Short: "Check code for issues",
		Long: `Check Go files for issues and optionally fix them.

Exit codes:
  0  no issues at or above --fail-on
  1  issues at or above --fail-on
  2  usage or configuration error
  3  internal error`,
		Example: `  serenity check ./...
  serenity check --write ./...
  serenity check --changed                         # only the issues that this branch adds
  serenity check --since HEAD                      # only the issues of the work not committed yet
  serenity check --staged                          # only the issues of the next commit, for a hook
  serenity check -f json ./...                     # one JSON document for scripts and agents
  serenity check -f concise ./...                  # one line per issue
  serenity check -f markdown=report.md ./...       # a table for a comment or a wiki
  serenity check -f github -f sarif=serenity.sarif # GitHub annotations plus a SARIF file`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if threads > 0 {
				runtime.GOMAXPROCS(int(threads))
			}

			gcpolicy.Tune()

			opts.ConfigPath, _ = cmd.Flags().GetString("config")

			err := check.Run(cmd, args, opts)
			tellsNews = opts.ForPeople

			return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
		},
	}

	cmd.Flags().Uint16Var(&threads, "threads", 0, "Threads to use at most (default one for each CPU)")
	addCheckFlags(cmd.Flags(), opts)

	return cmd
}

func addCheckFlags(flags *pflag.FlagSet, opts *check.CheckOptions) {
	flags.Int("max-issues", 0,
		"Most issues to report, 0 for no limit (default 20, all in GitHub Actions, or issues.max)")
	flags.BoolVar(&opts.Changed, "changed", false,
		"Report only the issues that this branch adds, compared with the default one of origin or git.base")
	flags.StringVar(&opts.Since, "since", "",
		"Same as --changed, compared with another branch or commit, such as origin/develop or HEAD")
	flags.BoolVar(&opts.Staged, "staged", false,
		"Report only the issues that the next commit adds: it checks what git has staged, and not the files")
	flags.BoolVarP(&opts.Unsafe, "unsafe", "u", false, "Apply unsafe fixes (requires --write)")
	flags.BoolVarP(&opts.Write, "write", "w", false, "Write changes to files")
	flags.Int64VarP(&opts.MaxFileSize, "max-file-size", "m", 0,
		"Skip files with more bytes, 0 for no limit (default 0, or files.maxSize)")
	flags.StringArrayVarP(&opts.Formats, "format", "f", nil,
		"Output format: pretty (default, stderr), concise, json, sarif, github or markdown (stdout).\n"+
			"Add =<file> to write to a file. Repeat to emit several, e.g. -f github -f sarif=serenity.sarif.\n"+
			"Falls back to $SERENITY_FORMAT (comma-separated). In GitHub Actions, the default also\n"+
			"annotates the lines and adds a table to the page of the run")
	flags.StringVar(&opts.FailOn, "fail-on", "",
		"Lowest severity that exits with 1: error, warn, info or never (default warn, or issues.failOn)")
}

func init() {
	rootCmd.AddCommand(NewCheckCmd())
}
