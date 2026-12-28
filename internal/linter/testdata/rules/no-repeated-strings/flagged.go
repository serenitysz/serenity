package sample

import (
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
)

type job struct{ State, Kind string }

var errGone = errors.New("the job is gone")

func start(j *job) {
	if j.State == "running" { // want `string "running" is in this file 3 times; limit is 2, so make it a constant`
		return
	}

	j.State = "running"
}

func (j job) isActive() bool {
	switch j.State {
	case "running", "waiting":
		return true
	}

	return false
}

// Every form of code that a string can be in counts.
func forms(m map[string]int, name string) (string, error) {
	total := m["total"] // want `string "total" is in this file 9 times; limit is 2, so make it a constant`
	names := []string{"total", name}
	j := job{Kind: "total"}

	var (
		label = "total"
		again = ("total")
	)

	run(func() { println("total" + name) })

	if strings.HasPrefix(name, "total") && total > 0 {
		return "total", errors.New("total")
	}

	return label + again + j.Kind + names[0], errGone
}

func answer(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/users":
		w.Header().Set("Content-Type", "text/csv") // want `string "Content-Type" is in this file 3 times; limit is 2, so make it a constant` `string "text/csv" is in this file 3 times; limit is 2, so make it a constant`
	case "/orders":
		w.Header().Set("Content-Type", "text/csv")
	default:
		w.Header().Set("Content-Type", "text/csv")
	}
}

// The spelling is that of the code, also for one between backquotes. A long text is cut in the message.
func queries[T any](query func(string) T) []T {
	return []T{
		query(`select "id" from users`), // want `string "select \"id\" from users" is in this file 3 times; limit is 2, so make it a constant`
		query(`select "id" from users`),
		query(`select "id" from users`),
		query("first line\nsecond line"), // want `string "first line\nsecond line" is in this file 3 times; limit is 2, so make it a constant`
		query("first line\nsecond line"),
		query("first line\nsecond line"),
		query("the names of all the users who are not in a group, by their age"), // want `string "the names of all the users who are not i..." is in this file 3 times; limit is 2, so make it a constant`
		query("the names of all the users who are not in a group, by their age"),
		query("the names of all the users who are not in a group, by their age"),
		query("não é possível gravar a configuração do usuário"), // want `string "não é possível gravar a configuraçã..." is in this file 3 times; limit is 2, so make it a constant`
		query("não é possível gravar a configuração do usuário"),
		query("não é possível gravar a configuração do usuário"),
		query("日本語"), // want `string "日本語" is in this file 3 times; limit is 2, so make it a constant`
		query("日本語"),
		query("日本語"),
	}
}

// What a logger gets does not count, but the others do.
func save(path string) error {
	log.Print("lost connection")
	log.Print("lost connection")

	if path == "" {
		return errors.New("lost connection") // want `string "lost connection" is in this file 3 times; limit is 2, so make it a constant`
	}

	err := os.WriteFile(path, []byte("lost connection"), 0o600)
	if err != nil {
		log.Print("lost connection")
	}

	return errors.Join(err, errors.New("lost connection"))
}

func init() { os.Setenv("SAMPLE_MODE", "") } // want `string "SAMPLE_MODE" is in this file 3 times; limit is 2, so make it a constant`

func init() {
	if os.Getenv("SAMPLE_MODE") == "" {
		os.Unsetenv("SAMPLE_MODE")
	}
}

func run(f func()) { f() }

// A name that only ends in log is not that of a logger.
func look(catalog, blog, dialog, backlog interface{ Get(name string) string }) (string, string) {
	return catalog.Get("color") + blog.Get("color"), // want `string "color" is in this file 4 times; limit is 2, so make it a constant`
		dialog.Get("color") + backlog.Get("color")
}
