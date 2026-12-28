package sample

import (
	"bytes"
	"net/http"
	"os"
)

var _ = os.Args

func two() {
	var client *http.Client = newClient()                     // want `declaration of "client" repeats the type of the value; drop "*http.Client"`
	var texts map[http.ConnState]*bytes.Buffer = newBuffers() // want `declaration of "texts" repeats the type of the value; drop "map[http.ConnState]*bytes.Buffer"`
	var second, third = client, texts
	_, _ = second, third
}
