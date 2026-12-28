package cmd

import (
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
)

func TestUsageErrors(t *testing.T) {
	for _, tt := range []struct{ args, message, hint string }{
		{"check --max-issue 3", "unknown flag --max-issue", "did you mean --max-issues?"},
		{"check --failOn warn", "unknown flag --failOn", "did you mean --fail-on?"},
		{"check --no-colour", "unknown flag --no-colour", "did you mean --no-color?"},
		{"check --zzz", "unknown flag --zzz", "run serenity check --help"},
		{"check -x", "unknown flag -x", "run serenity check --help"},
		{"check --max-issues many", `--max-issues takes a whole number from 0 to 65535, not "many"`, "run serenity check --help"},
		{"check --max-issues -1", `--max-issues takes a whole number from 0 to 65535, not "-1"`, "run serenity check --help"},
		{"check --max-file-size -1", `--max-file-size takes a whole number, not "-1"`, "run serenity check --help"},
		{"check --threads 65536", `--threads takes a whole number from 0 to 65535, not "65536"`, "run serenity check --help"},
		{"check --write=maybe", `--write takes true or false, not "maybe"`, "run serenity check --help"},
		{"check --config", "flag needs an argument: --config", "run serenity check --help"},
		{"--write ./...", "unknown flag --write", "did you mean serenity check --write?"},
		{"chek", `unknown command "chek" for serenity`, "did you mean serenity check?"},
		{"./...", `unknown command "./..." for serenity`, "did you mean serenity check ./...?"},
		{"lint", `unknown command "lint" for serenity`, "the commands are cache, check, "},
		{"cache cleann", `unknown command "cleann" for serenity cache`, "did you mean serenity cache clean?"},
		{"cache info x", `serenity cache info takes no arguments, not "x"`, "run serenity cache info --help"},
	} {
		started = false
		rootCmd.SetArgs(strings.Fields(tt.args))

		cmd, err := rootCmd.ExecuteC()
		if err == nil || started {
			t.Errorf("%s: got %v, started = %t", tt.args, err, started)
			continue
		}

		err = usageError(cmd, err)
		if exception.ExitCode(err) != exception.ExitUsage || exception.Message(err) != tt.message {
			t.Errorf("%s: got %q, want %q", tt.args, exception.Message(err), tt.message)
		}

		if !strings.HasPrefix(exception.Hint(err), tt.hint) {
			t.Errorf("%s: got hint %q, want %q", tt.args, exception.Hint(err), tt.hint)
		}
	}
}

func TestFormatValues(t *testing.T) {
	t.Parallel()

	for args, want := range map[string][]string{
		"check --nope":                             nil,
		"check -f json --nope":                     {"json"},
		"check --nope -f=json":                     {"json"},
		"check --format json --format=sarif=a.txt": {"json", "sarif=a.txt"},
		"check -fjson":                             {"json"},
		"check -f":                                 {""},
		"check -- -f json":                         nil,
	} {
		if got := formatValues(strings.Fields(args)); !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", args, got, want)
		}
	}
}
