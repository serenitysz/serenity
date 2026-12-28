package sample

const (
	MAX_SIZE = 1
	MAX_2    = 2 // want `name "MAX_2" should be "Max2"`
)

var (
	base_url  string // want `name "base_url" should be "baseURL"`
	HTTP_code int    // want `name "HTTP_code" should be "HTTPCode"`
	user_id   int    // want `name "user_id" should be "userId"`
	userId    int
	grpcUrl   string // want `name "grpcUrl" should be "grpcURL"`
	useGrpc   bool   // want `name "useGrpc" should be "useGRPC"`
)
