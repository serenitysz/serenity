package sample

import "net/http"

var client *http.Client = newClient() // want `declaration of "client" repeats the type of the value; drop "*http.Client"`
