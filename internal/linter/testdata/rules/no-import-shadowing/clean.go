package sample

import (
	_ "net/http/pprof"
	"net/url"
	"testing"

	"github.com/matryer/is"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	str "strconv"
	. "strings"
)

// A field, a method and what has no body hide nothing.

type request struct {
	url *url.URL
}

func (r request) require() {}

type client interface {
	get(url string, assert int) (is string)
	url() string
}

type handler func(url string) (str int)

type store[url any] struct{ value url }

func inAssembly(url string) (str int)

// These are other names, or the names of other things.

func use(address *url.URL, Url string) string {
	link := request{url: address}

	goto str
str:
	for strconv := range 3 {
		pprof, strings := link.url, str.Itoa(strconv)
		_, _ = pprof, strings
	}

	return ToLower(Url)
}

// People use some packages by a value that knows the test.

func TestUse(t *testing.T) {
	is, assert := is.New(t), assert.New(t)
	require := require.New(t)

	is.True(true)
	assert.True(true)
	require.True(true)
}

type suite struct{ t *testing.T }

func (s *suite) T() *testing.T { return s.t }

func (s *suite) TestUse() {
	assert := assert.New(s.T())
	assert.True(true)
}

// The package may have another name than its path says, since the file does not use this one.

func open(address string) *redis.Client {
	v9 := address
	return redis.NewClient(&redis.Options{Addr: v9})
}
