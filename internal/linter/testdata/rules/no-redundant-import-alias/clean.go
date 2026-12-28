package sample

import (
	"bytes"
	crypto "crypto/md5"
	_ "embed"
	v2 "math/rand/v2"
	neturl "net/url"
	. "strings"

	autoscaling "example.com/api/autoscaling/v2"
	v3 "example.com/api/batch/v3"
	yaml "gopkg.in/yaml.v3"
)

var _, _, _, _ = v2.Int, autoscaling.X, v3.X, crypto.New

func decode(u *neturl.URL, out any) error {
	return yaml.Unmarshal(bytes.TrimSpace([]byte(ToLower(u.Path))), out)
}
