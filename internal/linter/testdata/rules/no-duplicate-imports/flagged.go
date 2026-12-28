package sample

import (
	"fmt"
	"net/http"
	web "net/http" // want `package "net/http" is imported already; use that import and drop this one`
	"net/url"

	first "strings"

	"strings" // want `package "strings" is imported already as "first"; use that import and drop this one`

	second "strings" // want `package "strings" is imported already as "first"; use that import and drop this one`
)

import link "net/url" // want `package "net/url" is imported already; use that import and drop this one`

import "fmt" // want `package "fmt" is imported already; use that import and drop this one`

import (
	/* before */
	// want `package "fmt" is imported already; use that import and drop this one`
	/* in the line */ print "fmt" // after
)

var _ = []any{http.MethodGet, web.MethodGet, url.Parse, link.Parse, first.ToLower, second.ToLower, strings.ToLower, print.Println}
