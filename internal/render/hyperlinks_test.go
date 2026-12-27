package render

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSupportsHyperlinks(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"nothing known", map[string]string{"TERM": "xterm-256color"}, false},
		{"empty", nil, false},
		{"iTerm2", map[string]string{"TERM_PROGRAM": "iTerm.app", "TERM_PROGRAM_VERSION": "3.5.10"}, true},
		{"old iTerm2", map[string]string{"TERM_PROGRAM": "iTerm.app", "TERM_PROGRAM_VERSION": "3.0.15"}, false},
		{"Terminal.app", map[string]string{"TERM_PROGRAM": "Apple_Terminal", "TERM_PROGRAM_VERSION": "455"}, false},
		{"WezTerm", map[string]string{"TERM_PROGRAM": "WezTerm", "TERM_PROGRAM_VERSION": "20240203-110809-5046fc22"}, true},
		{"Ghostty", map[string]string{"TERM_PROGRAM": "ghostty"}, true},
		{"Zed", map[string]string{"TERM_PROGRAM": "zed"}, true},
		{"Orca", map[string]string{"TERM_PROGRAM": "Orca"}, true},
		{"Warp", map[string]string{"TERM_PROGRAM": "WarpTerminal"}, true},
		{"VS Code", map[string]string{"TERM_PROGRAM": "vscode", "TERM_PROGRAM_VERSION": "1.106.0"}, true},
		{"VS Code 1.72", map[string]string{"TERM_PROGRAM": "vscode", "TERM_PROGRAM_VERSION": "1.72.0"}, true},
		{"old VS Code", map[string]string{"TERM_PROGRAM": "vscode", "TERM_PROGRAM_VERSION": "1.71.2"}, false},
		{"Cursor", map[string]string{"TERM_PROGRAM": "vscode", "TERM_PROGRAM_VERSION": "0.50.1", "CURSOR_TRACE_ID": "x"}, true},
		{"GNOME Terminal", map[string]string{"TERM": "xterm-256color", "VTE_VERSION": "7600"}, true},
		{"VTE that crashes on links", map[string]string{"VTE_VERSION": "5000"}, false},
		{"old VTE", map[string]string{"VTE_VERSION": "4602"}, false},
		{"strange VTE", map[string]string{"VTE_VERSION": "new"}, false},
		{"Konsole", map[string]string{"KONSOLE_VERSION": "230804"}, true},
		{"old Konsole", map[string]string{"KONSOLE_VERSION": "200401"}, false},
		{"Windows Terminal", map[string]string{"WT_SESSION": "5a1c"}, true},
		{"kitty", map[string]string{"TERM": "xterm-kitty"}, true},
		{"Alacritty", map[string]string{"TERM": "alacritty"}, true},
		{"foot", map[string]string{"TERM": "foot"}, true},
		{"Ghostty over SSH", map[string]string{"TERM": "xterm-ghostty"}, true},
		{"dumb", map[string]string{"TERM": "dumb", "TERM_PROGRAM": "ghostty"}, false},

		{"CI", map[string]string{"CI": "true", "TERM_PROGRAM": "ghostty"}, false},
		{"CI=false", map[string]string{"CI": "false", "TERM_PROGRAM": "ghostty"}, true},
		{"TeamCity", map[string]string{"TEAMCITY_VERSION": "2025.1", "TERM_PROGRAM": "ghostty"}, false},

		// A multiplexer keeps the variables of the terminal it was started from.
		{"tmux", map[string]string{"TMUX": "/tmp/s", "TERM_PROGRAM": "tmux", "TERM_PROGRAM_VERSION": "3.4"}, true},
		{"tmux 3.5a", map[string]string{"TMUX": "/tmp/s", "TERM_PROGRAM": "tmux", "TERM_PROGRAM_VERSION": "3.5a"}, true},
		{"tmux 3.3a", map[string]string{"TMUX": "/tmp/s", "TERM_PROGRAM": "tmux", "TERM_PROGRAM_VERSION": "3.3a", "VTE_VERSION": "7600"}, false},
		{"tmux without a name", map[string]string{"TMUX": "/tmp/s", "TERM_PROGRAM": "iTerm.app", "TERM_PROGRAM_VERSION": "3.5"}, false},
		{"screen", map[string]string{"STY": "1.pts", "VTE_VERSION": "7600"}, false},
	}

	for _, c := range cases {
		if got := SupportsHyperlinks(func(key string) string { return c.env[key] }); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestLink(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	const url = "https://example.com"

	t.Setenv(HyperlinksEnv, "")

	if got := Link(file, "text", url); got != url {
		t.Errorf("in a file: got %q", got)
	}

	t.Setenv(HyperlinksEnv, "1")

	if got := Link(file, "text", url); got != "\x1b]8;;"+url+"\x1b\\text\x1b]8;;\x1b\\" {
		t.Errorf("turned on: got %q", got)
	}
}
