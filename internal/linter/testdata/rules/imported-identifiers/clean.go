package sample

import (
	b64 "encoding/base64"
	"fmt"
	urlpkg "net/url"
)

func encode(u *urlpkg.URL) string {
	return b64.StdEncoding.EncodeToString([]byte(fmt.Sprint(u)))
}
