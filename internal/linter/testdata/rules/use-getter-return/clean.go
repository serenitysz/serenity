package sample

import (
	"context"
	"net/http"

	"github.com/labstack/echo/v4"
)

func GetName() string { return "" }

func (c *cache) Get(key string) (int, error) { return c.items[key], nil }

func GetLast() (err error, value int) { return nil, 0 }

func getSize(name string) int { return len(name) }

func Reset() {}

func Forget() error { return nil }

// Get is not a word of these names.
func Getaway() {}

func getaway() {}

func Getúlio() {}

type (
	request  struct{ target string }
	response struct{}
	handler  struct{}
	router   struct{}

	reader       interface{ Read(p []byte) (int, error) }
	stringWriter interface{ WriteString(text string) }

	Context interface{ JSON(value any) error }
	Handler func(c Context) error
)

// The value goes out through a parameter.
func GetInto(key string, value *int) error { return nil }

func GetAny(key string, value any) error { return nil }

func GetEmpty(key string, value interface{}) {}

func GetBytes(key string, dst []byte) error { return nil }

func GetMap(dst map[string]int) error { return nil }

func GetEach(visit func(int)) error { return nil }

func GetPair(values ...any) error { return nil }

func GetText(name string, w stringWriter) error { return nil }

func GetCopy(src, dst reader) error { return nil }

func GetField(name string, out reader) error { return nil }

func getAll(ctx context.Context, dest reader) {}

// Get is the HTTP method these handle.
func (handler) Get(w http.ResponseWriter, r *http.Request) {}

func (handler) getUsers(w http.ResponseWriter, r *http.Request, page int) {}

func (handler) GetPage(page int, w http.ResponseWriter, r *http.Request) {}

func (handler) GetUser(c echo.Context) error { return nil }

func (handler) GetItem(c Context) error { return nil }

func (r *router) Get(path string, h http.HandlerFunc) {}

func (r *router) GetFrom(path string, h http.Handler) {}

func (r *router) get(path string, h ...Handler) {}

// An error is what these get.
func (r *response) GetError() error { return nil }

func (r *response) GetLastErr() error { return nil }

type Error struct{ cause error }

func (e *Error) Get(key string) error { return e.cause }

func getCause(err error) error { return err }
