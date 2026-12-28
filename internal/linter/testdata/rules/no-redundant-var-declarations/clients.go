package sample

import (
	"bytes"
	"net/http"
)

func newClient() *http.Client { return nil }

func newBuffers() map[http.ConnState]*bytes.Buffer { return nil }
