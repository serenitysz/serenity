package cmd

import (
	"os"
	"strings"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/suggest"
	"github.com/spf13/cobra"
)

func newCompletionCmd() *cobra.Command {
	shells := []string{"bash", "zsh", "fish", "powershell"}

	return &cobra.Command{
		Use:     "completion <shell>",
		Short:   "Print a completion script for your shell",
		Long:    "Print the script that completes commands and flags in bash, zsh, fish or powershell.",
		GroupID: ownGroup,
		Example: `  source <(serenity completion bash)
  serenity completion zsh > "${fpath[1]}/_serenity"
  serenity completion fish | source
  serenity completion powershell | Out-String | iex`,
		ValidArgs: shells,
		Args:      cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch root, shell := cmd.Root(), strings.Join(args, ""); shell {
			case "":
				return cmd.Help()
			case "bash":
				return root.GenBashCompletionV2(os.Stdout, true)
			case "zsh":
				return root.GenZshCompletion(os.Stdout)
			case "fish":
				return root.GenFishCompletion(os.Stdout, true)
			case "powershell":
				return root.GenPowerShellCompletionWithDesc(os.Stdout)
			default:
				return exception.WithHint(exception.CommandError("unknown shell %q", shell), suggest.Hint(shell, shells...))
			}
		},
	}
}

func init() {
	rootCmd.AddCommand(newCompletionCmd())
}
