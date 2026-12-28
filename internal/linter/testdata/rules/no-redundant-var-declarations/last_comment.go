package sample

import (
	"net/http" // for the client
	"os"
)

var commented *http.Client = newClient() // want `declaration of "commented" repeats the type of the value; drop "*http.Client"`

var home string = os.Getenv("HOME")
