package main

import (
	"fmt"
	"os"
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

// Every run also pays for what the packages do before main: one regular expression can take 1 ms there. What only
// some runs need waits in the function that uses it, or in a sync.OnceValue.
func TestStartup(t *testing.T) {
	t.Parallel()

	const most = 8 << 10 // bytes

	run := exec.Command(os.Args[0], "-test.run=^$")
	run.Env = append(os.Environ(), "GODEBUG=inittrace=1")

	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	found := 0

	for line := range strings.Lines(string(out)) {
		var (
			path      string
			at, clock float64
			bytes     int
		)

		n, _ := fmt.Sscanf(line, "init %s @%f ms, %f ms clock, %d bytes", &path, &at, &clock, &bytes)
		name, ours := strings.CutPrefix(path, "github.com/serenitysz/serenity/")

		if n < 4 || !ours {
			continue
		}

		found++

		// The commands with their flags, and the first look at the environment.
		if name != "cmd" && name != "internal/render" && bytes > most {
			t.Errorf("%s takes %d bytes before main, and no more than %d are fine", name, bytes, most)
		}
	}

	if found == 0 {
		t.Errorf("no package of ours in\n%s", out)
	}
}
