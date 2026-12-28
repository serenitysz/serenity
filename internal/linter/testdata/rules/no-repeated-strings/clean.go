package sample

import (
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"
)

// A declaration of a constant gives a string its name.
const (
	release = "release"
	debug   = "debug"
	alias   = "release"
	other   = "release"
	third   = "release"
)

// The strings of a variable of the package are its data.
var kinds = map[string][]string{
	"file":   {"content", "mode", "owner"},
	"folder": {"mode", "owner"},
	"link":   {"target", "mode", "owner"},
}

var modes = []func() string{
	func() string { return "strict" },
	func() string { return "strict" },
	func() string { return "strict" },
}

func twice(mode string) string {
	if mode == "production" {
		return "production"
	}

	const (
		local = "local file"
		same  = "local file"
		again = "local file"
	)

	return release
}

// A name says no more than these do: those without a letter or a digit, and very short ones.
func separators(parts []string) string {
	line := strings.Join(parts, ", ") + "\r\n" + "----" + " | " + "a" + "id" + "é1"
	page := strings.Join(parts, ", ") + "\r\n" + "----" + " | " + "a" + "id" + "é1"
	text := strings.Join(parts, ", ") + "\r\n" + "----" + " | " + "a" + "id" + "é1"

	return line + page + text + "" + "" + ""
}

// A format has to be next to its arguments, since these must match.
func formats(w io.Writer, name string, err error) error {
	fmt.Fprintf(w, "hello %s\n", name)
	fmt.Fprintf(w, "hello %s\n", name)
	fmt.Fprintf(w, "hello %s\n", name)

	if name == "" {
		return fmt.Errorf("read the name: %w", err)
	} else if name == "." {
		return fmt.Errorf("read the name: %w", err)
	}

	return fmt.Errorf("read the name: %w", err)
}

// A key of a literal is a name already, as that of a field is.
func keys(name string) []map[string]any {
	return []map[string]any{
		{"name": name, "active": true},
		{"name": name, "active": false},
		{"name": name},
		{"name": name, "active": true},
	}
}

type server struct {
	log, l *slog.Logger
	Logger *log.Logger
}

// What a logger or panic gets is there for people to read.
func (s server) logs(step int, count int) {
	log.Println("no answer")
	s.Logger.Println("no answer")
	s.log.Info("no answer", "step", step, slog.Int("step", count))
	s.l.Error("no answer", "step", step, "count", count)
	s.l.Error("no answer", "step", step, "count", count)
	s.l.DebugContext(nil, "no answer", "step", step, "count", count)
	slog.Warn("no answer", "step", step, slog.Int("step", count))

	switch step {
	case 1:
		panic("unreachable")
	case 2:
		panic("unreachable")
	}

	panic("unreachable")
}

// So does the client of a server.
func (s server) serve(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		http.Error(w, "not allowed", http.StatusMethodNotAllowed)
	case http.MethodPut:
		http.Error(w, "not allowed", http.StatusMethodNotAllowed)
	default:
		http.Error(w, "not allowed", http.StatusMethodNotAllowed)
	}
}

type event struct{}

func (e event) Str(key, value string) event { return e }

func (e event) Log(pairs ...any) {}

// Neither do the methods of what one returns count.
func chains(newLogger func() event, level func() event, name string) {
	newLogger().Str("user", name).Str("user", name).Log("saved", name)
	newLogger().Str("user", name).Log("saved", name)
	level().Log("saved", name)
}

// Struct tags are not values.
func tags() any {
	type (
		first struct {
			Name string `json:"name,omitempty"`
		}
		second struct {
			Name string `json:"name,omitempty"`
		}
		third struct {
			Name string `json:"name,omitempty"`
		}
	)

	return []any{first{}, second{}, third{}}
}

// The code writes these in two ways, which could mean something.
func spellings() []string {
	return []string{"plain text", `plain text`, "plain text", `plain text`}
}

func numbers() []any {
	return []any{12345, 12345, 12345, 'a', 1.2345, 1.2345, 1.2345, 12345i, 12345i, 12345i}
}

func main() { os.Exit(len(kinds) + len(modes) + len(debug+alias+other+third)) }

type printer interface{ Print(args ...any) }

func names(klog, grpclog, errlog, appLog, my_log, requestLogger, LOG printer, s struct{ Log, log printer }) {
	klog.Print("klog", "klog", "klog")
	grpclog.Print("grpclog", "grpclog", "grpclog")
	errlog.Print("errlog", "errlog", "errlog")
	appLog.Print("appLog", "appLog", "appLog")
	my_log.Print("my_log", "my_log", "my_log")
	requestLogger.Print("requestLogger", "requestLogger", "requestLogger")
	LOG.Print("LOG", "LOG", "LOG")
	s.Log.Print("s.Log", "s.Log", "s.Log")
	s.log.Print("s.log", "s.log", "s.log")
}
