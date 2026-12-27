package config

import (
	"os"
	"path/filepath"
	"testing"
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

func TestReadSetsRoot(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "serenity.json")
	writeConfig(t, path, `{"files":{"exclude":["**/*_test.go"]}}`)

	cfg, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Root != dir {
		t.Fatalf("Root = %q, want the config's directory %q", cfg.Root, dir)
	}
}
