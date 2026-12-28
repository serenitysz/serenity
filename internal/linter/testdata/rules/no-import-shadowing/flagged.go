package sample

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/url"
	"path"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/openai/openai-go/v3"
	toml "github.com/pelletier/go-toml/v2"
	"gopkg.in/ini.v1"
)

var defaults = rand.N(10) + len(path.Base("a/b")) + len(ini.DefaultSection)

func parameters(url *url.URL, path string, size int, bytes ...byte) {} // want `"url" hides the import of "net/url"; use another name` `"path" hides the import of "path"; use another name` `"bytes" hides the import of "bytes"; use another name`

func results() (errors []error, fmt string) { return nil, "" } // want `"errors" hides the import of "errors"; use another name` `"fmt" hides the import of "fmt"; use another name`

type reader struct{ io.Reader }

func (strings reader) receiver() {} // want `"strings" hides the import of "strings"; use another name`

func typeParameters[io any, T fmt.Stringer](value io) {} // want `"io" hides the import of "io"; use another name`

func variables() error {
	url, err := url.Parse("example.com") // want `"url" hides the import of "net/url"; use another name`
	if err != nil {
		return fmt.Errorf("parse: %w", err)
	}

	var strings, words = strings.Fields(url.Path), 2 // want `"strings" hides the import of "strings"; use another name`
	const rand = 4                                   // want `"rand" hides the import of "math/rand/v2"; use another name`
	type bytes []byte                                // want `"bytes" hides the import of "bytes"; use another name`

	io := func(toml string) { _ = strings } // want `"io" hides the import of "io"; use another name` `"toml" hides the import of "github.com/pelletier/go-toml/v2"; use another name`

	for path := range words { // want `"path" hides the import of "path"; use another name`
		io(string(bytes{byte(path), rand}))
	}

	for _, yaml := range strings { // want `"yaml" hides the import of "github.com/goccy/go-yaml"; use another name`
		io(yaml)
	}

	return nil
}

func statements(found chan string, value any) {
	if errors := errors.New("none"); errors != nil { // want `"errors" hides the import of "errors"; use another name`
		panic(errors)
	}

	switch fmt := value.(type) { // want `"fmt" hides the import of "fmt"; use another name`
	case string:
		_ = fmt
	}

	select {
	case path, ok := <-found: // want `"path" hides the import of "path"; use another name`
		_, _ = path, ok
	}

	for io := 0; io < 3; io++ { // want `"io" hides the import of "io"; use another name`
	}
}

func connect(openai *openai.Client) {} // want `"openai" hides the import of "github.com/openai/openai-go/v3"; use another name`

// Each scope has its own variable, but the others only get another value.

func scopes() {
	url, err := url.Parse("a") // want `"url" hides the import of "net/url"; use another name`
	url, second := url, err

	{
		url, third := url, second // want `"url" hides the import of "net/url"; use another name`
		url, fourth := url, third
		_, _ = url, fourth
	}

	func(path string) { // want `"path" hides the import of "path"; use another name`
		path, rest := path, 2
		_, _ = path, rest
	}("")
}

var literal = func(bytes int) int { return bytes } // want `"bytes" hides the import of "bytes"; use another name`

func decode() (any, error) {
	var value any
	return value, errors.Join(yaml.Unmarshal(nil, &value), toml.Unmarshal(nil, &value), errors.New(strings.ToLower("A")), bytes.ErrTooLarge)
}
