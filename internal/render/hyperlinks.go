package render

import (
	"os"
	"strconv"
	"strings"
)

// An OSC 8 hyperlink is LinkStart, the URI, LinkEnd, the text, and LinkClose: an empty link.
const (
	LinkStart = "\x1b]8;;"
	LinkEnd   = "\x1b\\"
	LinkClose = LinkStart + LinkEnd
)

// HyperlinksEnv turns hyperlinks on with 1 and off with 0, whatever the terminal is.
const HyperlinksEnv = "SERENITY_HYPERLINKS"

// Link returns text as a hyperlink when f shows them, and the URL when it does not.
func Link(f *os.File, text, url string) string {
	override := os.Getenv(HyperlinksEnv)
	if override != "1" && (override == "0" || !IsTerminal(f) || !SupportsHyperlinks(os.Getenv)) {
		return url
	}

	return LinkStart + url + LinkEnd + text + LinkClose
}

// SupportsHyperlinks reports whether the terminal that getenv describes shows OSC 8 hyperlinks.
// There is no way to ask a terminal, so it knows them by the variables they set, and by the
// first version with links. It is false in CI, whose logs are not a terminal's.
func SupportsHyperlinks(getenv func(string) string) bool {
	if ci := getenv("CI"); ci != "" && ci != "false" || getenv("TEAMCITY_VERSION") != "" {
		return false
	}

	term := getenv("TERM")
	program, version := getenv("TERM_PROGRAM"), getenv("TERM_PROGRAM_VERSION")

	// Inside a multiplexer, the other variables can be those of the terminal it was started
	// from. tmux passes links on, only to terminals that have them; screen drops them.
	switch {
	case term == "dumb" || getenv("STY") != "":
		return false
	case getenv("TMUX") != "":
		return program == "tmux" && versionAtLeast(version, "3.4")
	}

	switch program {
	case "ghostty", "Orca", "WarpTerminal", "WezTerm", "zed":
		return true
	case "iTerm.app":
		return versionAtLeast(version, "3.1")
	case "vscode":
		// Cursor has versions of its own.
		return getenv("CURSOR_TRACE_ID") != "" || versionAtLeast(version, "1.72")
	}

	switch term {
	case "alacritty", "alacritty-direct", "foot", "foot-extra", "wezterm", "xterm-ghostty", "xterm-kitty":
		return true
	}

	// GNOME Terminal and others with VTE 0.50.1 (0.50.0 crashes on links), and Konsole 20.12.
	return getenv("WT_SESSION") != "" ||
		versionAtLeast(getenv("VTE_VERSION"), "5001") ||
		versionAtLeast(getenv("KONSOLE_VERSION"), "201200")
}

// versionAtLeast compares the first two numbers of a version such as 3.5a or 1.72.0.
func versionAtLeast(version, least string) bool {
	major, minor, _ := strings.Cut(version, ".")
	leastMajor, leastMinor, _ := strings.Cut(least, ".")

	if got, want := leadingNumber(major), leadingNumber(leastMajor); got != want {
		return got > want
	}

	return leadingNumber(minor) >= leadingNumber(leastMinor)
}

// leadingNumber returns the number s starts with, or 0.
func leadingNumber(s string) int {
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}

	n, _ := strconv.Atoi(s[:end])

	return n
}
