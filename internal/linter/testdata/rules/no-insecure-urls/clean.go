package sample

const (
	secure   = "https://api.acme.com/v1"
	socket2  = "wss://acme.com"
	here     = "http://localhost:8080/"
	machine  = "http://127.0.0.1:3000"
	six2     = "http://[::1]:80/"
	private  = "http://192.168.0.1/admin"
	name     = "http://database:5432"
	unknown  = "http://%s/"
	start    = "http://"
	local    = "http://api.service.internal/"
	cluster  = "http://api.default.svc.cluster.local"
	example  = "http://www.example.com/a"
	schema   = "http://json-schema.org/draft-07/schema#"
	space    = "http://www.w3.org/2000/svg"
	schemas  = "http://schemas.xmlsoap.org/soap/envelope/"
	socket   = "http://acme-daemon.sock/status"
	text     = "use http:// or https://"
	other    = "ftp://acme.com"
	word     = "see http://acme.com"
	letter   = 'h'
	integer  = 1
	fraction = 1.5
)

// Names of formats and terms, which nobody asks for.
const (
	card     = "http://adaptivecards.io/schemas/adaptive-card.json"
	swagger  = "http://swagger.io/v2/schema.json#"
	document = "http://spdx.org/spdxdocs/ko/"
	doctype  = "http://www.ibm.com/data/dtd/v11/ibmxhtml1-transitional.dtd"
	property = `http://www.apple.com/DTDs/PropertyList-1.0.dtd`
	grant    = "http://oauth.net/grant_type/jwt/1.0/bearer"
	login    = "http://specs.openid.net/auth/2.0/identifier_select"
	metadata = "http://ns.adobe.com/xap/1.0/"
	services = "http://acme.com/api?WSDL"
)

// What these give has a signature, and getting it with https can need them.
const (
	issuer    = "http://crt.usertrust.com/AddTrustExternalCARoot.p7c"
	bundle    = "http://pki.acme.com/IssuedToThisCA.p7b"
	authority = "http://pki.acme.com/root.crt"
	revoked   = "http://crl3.digicert.com/sha2-ev-server-g3.crl"
	status    = "http://ocsp.digicert.com"
	signed    = "http://timestamp.apple.com/ts01"
)
