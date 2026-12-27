package sample

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

func GetName() string { return "" }

func (c *cache) Get(key string) (int, error) { return c.items[key], nil }

func GetLast() (err error, value int) { return nil, 0 }

func getReady() {}

func Reset() {}

func Forget() error { return nil }

// Get is not a word of these names.
func Getaway() {}

func Getúlio() {}

type (
	request  struct{ target string }
	response struct{}
	handler  struct{}
)

// The value goes out through a parameter.
func GetInto(key string, value *int) error { return nil }

func GetAny(key string, value any) error { return nil }

func GetEmpty(key string, value interface{}) {}

func GetBytes(key string, dst []byte) error { return nil }

func GetMap(dst map[string]int) error { return nil }

func GetEach(visit func(int)) error { return nil }

// Get is the HTTP method these handle.
func (handler) Get(w http.ResponseWriter, r *http.Request) {}

func (handler) GetUser(c echo.Context) error { return nil }

// An error is what these get.
func (r *response) GetError() error { return nil }

func (r *response) GetLastErr() error { return nil }

type Error struct{ cause error }

func (e *Error) Get(key string) error { return e.cause }
