package sample

import apiId "strings"

type HTTPServer struct {
	ID, URL string
	id      int
	idx     int
	Idle    bool
	Identity,
	Video string
	userID  int
	IDs     []int
	APIURL  string
	user_id int
}

type result interface {
	LastInsertId() (int64, error)
	GetUrl() string
}

type inserted struct{}

func (inserted) LastInsertId() (int64, error) { return 0, nil }

func url(uri, json string) string {
	ip, uid := apiId.ToLower(uri), json
	return ip + uid
}

const (
	kWh        = 1000
	utf8Name   = 1
	UTF8Name   = 2
	outfit88   = 3
	httpServer = 4
)

func urls(ids []int) {}

func parseURLs(apis []string) {}

//export getUserId
func getUserId() {}

//export GetUserId
func GetUserId() {}
