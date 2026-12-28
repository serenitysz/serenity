package cmd

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
)

func TestMigrate(t *testing.T) {
	const (
		reviveTOML  = "[rule.dot-imports]\n[rule.unhandled-error]\n"
		golangciYML = "version: \"2\"\nlinters: { default: none, enable: [nakedret, wrapcheck] }\n"
	)

	for name, tt := range map[string]struct {
		args  string
		want  string // the file after, or "" when there is none
		rules string
		err   string
	}{
		"plain":     {"revive", "serenity.json", "no-dot-imports", ""},
		"output":    {"revive -o lint.jsonc", "lint.jsonc", "no-dot-imports", ""},
		"config":    {"revive -c lint.jsonc", "lint.jsonc", "no-dot-imports", ""},
		"path":      {"--path .golangci.yml", "serenity.json", "no-bare-returns", ""},
		"similar":   {"golangci --similar", "serenity.json", "no-bare-returns no-unwrapped-errors", ""},
		"preset":    {"revive --preset=recommended --force", "serenity.json", "", ""},
		"dry run":   {"revive --dry-run", "", "", ""},
		"printed":   {"revive -o -", "", "", ""},
		"JSON":      {"revive --dry-run -f json", "", "", ""},
		"comments":  {"golangci --comments", "serenity.json", "no-bare-returns", ""},
		"which one": {"", "", "", "found more than one config: revive.toml, .golangci.yml"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())

			for path, content := range map[string]string{"revive.toml": reviveTOML, ".golangci.yml": golangciYML} {
				if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			cmd := newMigrateCmd()
			cmd.Flags().StringP("config", "c", "", "") // rootCmd has it
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs(strings.Fields(tt.args))

			if err := cmd.Execute(); (err == nil) != (tt.err == "") || err != nil && !strings.Contains(err.Error(), tt.err) {
				t.Errorf("got the error %v (hint %q)", err, exception.Hint(err))
			}

			if tt.want == "" {
				if files, _ := os.ReadDir("."); len(files) != 2 {
					t.Errorf("the folder has %v", files)
				}

				return
			}

			cfg, err := config.Read(tt.want)
			if err != nil {
				t.Fatal(err)
			}

			if on := strings.Join(slices.Sorted(maps.Keys(cfg.Linter.Rules)), " "); tt.rules != "" && on != tt.rules {
				t.Errorf("%s has %s", tt.want, on)
			}

			if preset := cfg.Linter.Preset; (preset == "none") != (tt.rules != "") {
				t.Errorf("%s has the preset %s", tt.want, preset)
			}
		})
	}
}
