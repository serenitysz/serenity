package cmd

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// helpOf returns what serenity help prints for a command.
func helpOf(t *testing.T, args ...string) string {
	t.Helper()

	var out bytes.Buffer

	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetArgs(append([]string{"help"}, args...))
	t.Cleanup(func() { rootCmd.SetOut(nil); rootCmd.SetErr(nil) })

	if err := rootCmd.Execute(); err != nil {
		t.Fatal(err)
	}

	return out.String()
}

func TestHelp(t *testing.T) {
	want := `Serenity cache dir

  Print the folder of the cache.

  usage    serenity cache dir [flags]
  docs     https://serenity-website-amber.vercel.app/docs/cache#location

  Global flags
  --config, -c <file>  Config file for all the code (default
                       the closest one to each file)
  --no-color           Remove color from the output
  --verbose            Print long lists of migrate in full
`
	if got := helpOf(t, "cache", "dir"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}

	for _, part := range []string{
		"\n  usage    serenity <command> [flags]\n",
		"\n  Check code\n  check         Find issues, and fix them with --write\n  explain       ",
		"\n\n  Set it up\n  config        ",
		"\n\n  Flags\n  --config, -c <file>  Config file",
		"\nRun serenity <command> --help to read about one of them.\n",
	} {
		if got := helpOf(t); !strings.Contains(got, part) {
			t.Errorf("no %q in\n%s", part, got)
		}
	}

	for _, part := range []string{
		"\n  Commands\n  clean  Remove the cache, or a part of it\n",
		"\nRun serenity cache <command> --help to read",
	} {
		if got := helpOf(t, "cache"); !strings.Contains(got, part) {
			t.Errorf("no %q in\n%s", part, got)
		}
	}

	for args, hint := range map[string]string{"help chek": "check", "help cache clea": "cache clean"} {
		rootCmd.SetArgs(strings.Fields(args))

		if err := rootCmd.Execute(); exception.Hint(err) != "did you mean serenity "+hint+"?" {
			t.Errorf("%s: got %v (hint %q)", args, err, exception.Hint(err))
		}
	}
}

// Every command must read well in a narrow terminal, and say what its flags take.
func TestHelpOfEveryCommand(t *testing.T) {
	const width = 62

	named := map[string]bool{}

	var visit func(cmd *cobra.Command, path []string)

	visit = func(cmd *cobra.Command, path []string) {
		named[cmd.Name()] = true

		for line := range strings.Lines(helpOf(t, path...)) {
			if n := utf8.RuneCountInString(line) - 1; n > width && !strings.HasPrefix(line, "  docs ") {
				t.Errorf("%s: %d columns: %s", cmd.CommandPath(), n, line)
			}
		}

		cmd.LocalFlags().VisitAll(func(flag *pflag.Flag) {
			if value, usage := pflag.UnquoteUsage(flag); usage == flag.Usage && value != "" {
				t.Errorf("%s --%s does not name its value", cmd.CommandPath(), flag.Name)
			} else if hasDefault := !strings.Contains("false 0 []", flag.DefValue); hasDefault && !strings.Contains(usage, flag.DefValue) {
				t.Errorf("%s --%s does not tell its default, %s", cmd.CommandPath(), flag.Name, flag.DefValue)
			}
		})

		if cmd.HasParent() && !cmd.Parent().HasParent() && !cmd.Parent().ContainsGroup(cmd.GroupID) && cmd.Name() != "help" {
			t.Errorf("%s is not in the help of serenity", cmd.CommandPath())
		}

		for _, sub := range cmd.Commands() {
			if sub.IsAvailableCommand() {
				visit(sub, append(path[:len(path):len(path)], sub.Name()))
			}
		}
	}

	visit(rootCmd, nil)

	for name := range pages {
		if !named[name] {
			t.Errorf("%s has a page and is not a command", name)
		}
	}
}
