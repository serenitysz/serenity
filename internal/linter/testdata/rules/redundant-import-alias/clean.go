package sample

import (
	"bytes"
	_ "embed"
	neturl "net/url"
	. "strings"

	yaml "gopkg.in/yaml.v3"
)

func decode(u *neturl.URL, out any) error {
	return yaml.Unmarshal(bytes.TrimSpace([]byte(ToLower(u.Path))), out)
}
