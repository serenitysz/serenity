package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

func TestSearchConfigPathUsesEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "serenity.json")

	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("SERENITY_CONFIG_PATH", path)

	got, err := SearchConfigPath()
	if err != nil {
		t.Fatal(err)
	}

	if got != path {
		t.Fatalf("expected env path %q, got %q", path, got)
	}
}

func TestSearchConfigPathReturnsEmptyWhenMissing(t *testing.T) {
	t.Setenv("SERENITY_CONFIG_PATH", "")
	t.Chdir(t.TempDir())

	got, err := SearchConfigPath()
	if err != nil {
		t.Fatal(err)
	}

	if got != "" {
		t.Fatalf("expected empty path, got %q", got)
	}
}

func TestApplyRecommendedPersistsMutations(t *testing.T) {
	useRecommended := true
	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{
			Use: true,
			Rules: rules.LinterRulesGroup{
				UseRecommended: &useRecommended,
			},
		},
	}

	ApplyRecommended(cfg)

	// The preset picks rules only: a plain check must never edit files because of it.
	if cfg.ShouldAutofix() {
		t.Fatal("the recommended preset turned on autofix")
	}

	if cfg.Linter.Rules.Imports == nil || !cfg.Linter.Rules.Imports.Use {
		t.Fatal("expected imports recommendations to be enabled")
	}

	if cfg.Linter.Rules.BestPractices == nil || !cfg.Linter.Rules.BestPractices.Use {
		t.Fatal("expected best practices recommendations to be enabled")
	}

	if cfg.Linter.Rules.Complexity == nil || !cfg.Linter.Rules.Complexity.Use {
		t.Fatal("expected complexity recommendations to be enabled")
	}
}

func TestReadChecksRuleExcludesAndSetsRoot(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "serenity.json")

	write := func(exclude string) {
		t.Helper()
		data := `{"linter":{"use":true,"rules":{"bestPractices":{"use":true,` +
			`"noMagicNumbers":{"severity":"warn","exclude":["` + exclude + `"]}}}}}`
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("**/*_test.go")
	cfg, err := Read(path)
	if err != nil {
		t.Fatalf("a valid exclude was rejected: %v", err)
	}
	if cfg.Root != dir {
		t.Fatalf("Root = %q, want the config's directory %q", cfg.Root, dir)
	}

	write("gen/[a-")
	_, err = Read(path)
	if err == nil || !strings.Contains(err.Error(), "linter.rules.bestPractices.noMagicNumbers.exclude") {
		t.Fatalf("a malformed exclude must fail and name its key, got %v", err)
	}
}
