package sample

const (
	api    = "http://api.acme.com/v1"             // want `anyone on the way can read and change what goes to "http://api.acme.com/v1"; use https`
	socket = "ws://acme.com:8080/feed"            // want `anyone on the way can read and change what goes to "ws://acme.com:8080/feed"; use wss`
	raw    = `http://user@acme.com?q=1`           // want `anyone on the way can read and change what goes to "http://user@acme.com?q=1"; use https`
	number = "http://8.8.8.8/"                    // want `anyone on the way can read and change what goes to "http://8.8.8.8/"; use https`
	six    = "http://[2001:4860:4860::8888]:80/x" // want `anyone on the way can read and change what goes to "http://[2001:4860:4860::8888]:80/x"; use https`
	format = "http://%s.acme.com/"                // want `anyone on the way can read and change what goes to "http://%s.acme.com/"; use https`
	fake   = "http://localhost.acme.com"          // want `anyone on the way can read and change what goes to "http://localhost.acme.com"; use https`
	specs  = "http://acme.com/inspections"        // want `anyone on the way can read and change what goes to "http://acme.com/inspections"; use https`
)

func get(ask func(string)) {
	ask("http://acme.com") // want `anyone on the way can read and change what goes to "http://acme.com"; use https`
}
