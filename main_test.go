package main

import (
	"os/exec"
	"strings"
	"testing"
)

// Every run pays for the packages the binary has, even those of commands it does not use: the
// clients that an updater used to bring made up a third of the startup time.
func TestDependencies(t *testing.T) {
	t.Parallel()

	out, err := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.Module.Path}}{{end}}", ".").Output()
	if err != nil {
		t.Skipf("no go command: %v", err)
	}

	for path := range strings.FieldsSeq(string(out)) {
		switch path {
		case "github.com/serenitysz/serenity", "github.com/spf13/cobra", "github.com/spf13/pflag",
			"github.com/inconshreveable/mousetrap", // of cobra, on Windows
			// Of serenity migrate. Both start in less than 0.05 ms.
			"github.com/goccy/go-yaml", "github.com/pelletier/go-toml/v2":
		default:
			t.Errorf("the binary has %s: measure what it adds to the startup before allowing it", path)
		}
	}
}
