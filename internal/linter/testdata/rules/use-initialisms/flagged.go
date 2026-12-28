package sample

type userId int // want `name "userId" should be "userID"`

type HttpServer struct { // want `name "HttpServer" should be "HTTPServer"`
	Url     string // want `name "Url" should be "URL"`
	baseUrl string // want `name "baseUrl" should be "baseURL"`
	Ids     []int  // want `name "Ids" should be "IDs"`
}

func (s *HttpServer) GetJson(rowIds []int) (apiKeyId string) { // want `name "GetJson" should be "GetJSON"` `name "rowIds" should be "rowIDs"` `name "apiKeyId" should be "apiKeyID"`
	dnsIp := "" // want `name "dnsIp" should be "dnsIP"`
	return dnsIp
}

func XmlHttpRequest() {} // want `name "XmlHttpRequest" should be "XMLHTTPRequest"`

var _userId int // want `name "_userId" should be "_userID"`

const (
	Utf8Name = 1 // want `name "Utf8Name" should be "UTF8Name"`
	isUtf8   = 2 // want `name "isUtf8" should be "isUTF8"`
	Url2     = 3 // want `name "Url2" should be "URL2"`
)

// What only a function sees starts in lower case.
func find(UserId int) (Url string) { // want `name "UserId" should be "userID"` `name "Url" should be "url"`
	HttpUrl, first := "", 1 // want `name "HttpUrl" should be "httpURL"`
	HttpUrl, second := "", 2
	UserId, third := 3, 4

	println(HttpUrl, UserId, first, second, third)

	return Url
}
