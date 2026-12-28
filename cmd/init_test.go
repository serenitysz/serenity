package cmd

import (
	"os"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
)

func TestInit(t *testing.T) {
	for name, tt := range map[string]struct {
		args   string
		there  string // the file that exists before
		want   string // the file after
		preset string
		err    string
		hint   string
	}{
		"plain":       {"", "", "serenity.json", "recommended", "", ""},
		"strict":      {"--preset strict", "", "serenity.json", "strict", "", ""},
		"none":        {"--preset=none -o serenity.jsonc", "", "serenity.jsonc", "none", "", ""},
		"unknown":     {"--preset stict", "", "", "", `unknown preset "stict"`, "did you mean strict? use recommended, strict, all or none"},
		"there":       {"", "serenity.json", "", "", "serenity.json already exists", "add --force to overwrite it"},
		"force":       {"--force --preset strict", "serenity.json", "serenity.json", "strict", "", ""},
		"other there": {"--force", "serenity.jsonc", "", "", "there is already a config, serenity.jsonc", "delete it first"},
		"old format":  {"--force", "serenity.yaml", "", "", `config file "serenity.yaml" is not JSON`, "convert it to serenity.json"},
		"own name":    {"-o lint.json", "serenity.json", "lint.json", "recommended", "", ""},
		"own there":   {"-o lint.json", "lint.json", "", "", "lint.json already exists", "add --force to overwrite it"},
		"not JSON":    {"-o serenity.toml", "", "", "", `config file "serenity.toml" is not JSON`, "convert it to serenity.json"},
		"no folder":   {"-o a/serenity.json", "", "", "", `the folder "a" does not exist`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())

			if tt.there != "" {
				if err := os.WriteFile(tt.there, []byte("before"), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			cmd := newInitCmd()
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs(strings.Fields(tt.args))

			err := cmd.Execute()

			if tt.err != "" {
				if exception.ExitCode(err) != exception.ExitUsage || !strings.Contains(err.Error(), tt.err) || !strings.HasPrefix(exception.Hint(err), tt.hint) {
					t.Errorf("got the error %v (hint %q)", err, exception.Hint(err))
				}

				if data, _ := os.ReadFile(tt.there); tt.there != "" && string(data) != "before" {
					t.Errorf("%s changed: %s", tt.there, data)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if cfg, err := config.Read(tt.want); err != nil || cfg.Linter.Preset != tt.preset || !strings.HasSuffix(cfg.Schema, "/schema.json") {
				t.Errorf("%s is %+v (%v)", tt.want, cfg, err)
			}
		})
	}
}
