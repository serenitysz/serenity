package cmd

import (
	"runtime"

	"github.com/serenitysz/serenity/internal/cmds/check"
	"github.com/serenitysz/serenity/internal/gcpolicy"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func NewCheckCmd() *cobra.Command {
	opts := &check.Options{}

	var threads uint16

	cmd := &cobra.Command{
		Use:     "check [path...]",
		Short:   "Find issues, and fix them with --write",
		GroupID: codeGroup,
		Long: `Find the issues in Go files, and fix them with --write. Without a path, it checks this folder and
all that is below it, other modules too. The rules for a file are those of the closest config to it, in
its folder or in one above.

The exit code is 1 when there are issues at or above --fail-on, 2 after an error, such as a mistake in
the config or a disk that is full, and 3 after a bug of Serenity.`,
		Example: `  serenity check ./...
  serenity check --write ./...       # and apply safe fixes
  serenity check --changed           # what this branch adds
  serenity check --since HEAD        # what is not committed
  serenity check --staged            # what git has staged
  serenity check -f json             # one JSON document
  serenity check -f concise          # one line per issue
  serenity check -f markdown=out.md  # a table in a file
  serenity check -f sarif=out.sarif  # for code scanning`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if threads > 0 {
				runtime.GOMAXPROCS(int(threads))
			}

			gcpolicy.Tune()

			opts.Again = typed()
			opts.ConfigPath, _ = cmd.Flags().GetString("config")

			err := check.Run(cmd, args, opts)
			tellsNews = opts.ForPeople

			return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
		},
	}

	addCheckFlags(cmd.Flags(), opts)
	cmd.Flags().Uint16Var(&threads, "threads", 0, "Use at most `n` threads (default one for each CPU)")

	return cmd
}

func addCheckFlags(flags *pflag.FlagSet, opts *check.Options) {
	flags.SortFlags = false

	flags.BoolVarP(&opts.Write, "write", "w", false, "Apply the safe fixes")
	flags.BoolVarP(&opts.Unsafe, "unsafe", "u", false, "With --write, apply the unsafe fixes too")
	flags.BoolVar(&opts.Changed, "changed", false,
		"Only the issues that this branch adds, compared with git.base or the default branch of origin")
	flags.StringVar(&opts.Since, "since", "",
		"The same, compared with a `ref`: another branch or a commit, such as origin/develop or HEAD")
	flags.BoolVar(&opts.Staged, "staged", false,
		"Only the issues that the next commit adds: it checks what git has staged, and not the files")
	flags.StringArrayVarP(&opts.Formats, "format", "f", nil,
		"Output `format`: pretty (default, stderr), concise, json, sarif, github or markdown (stdout). "+
			"Add =<file> to write to a file, and repeat it for several. "+
			"Without it, those of $SERENITY_FORMAT, with commas. "+
			"In GitHub Actions, the default also annotates the lines and adds a table to the page of the run")
	flags.StringVar(&opts.FailOn, "fail-on", "",
		"Lowest `severity` that exits with 1: error, warn, info or never (default warn, or issues.failOn)")
	flags.Uint16("max-issues", 0,
		"Stop after `n` issues, 0 for no limit (default 20, none in GitHub Actions, or issues.max)")
	flags.Uint64VarP(&opts.MaxFileSize, "max-file-size", "m", 0,
		"Skip files with more than `n` bytes, 0 for no limit (default 0, or files.maxSize)")
}

func init() {
	rootCmd.AddCommand(NewCheckCmd())
}
