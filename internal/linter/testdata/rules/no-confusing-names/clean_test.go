package sample

import "testing"

// A test has the name of what it tests.

func TestReadURL(t *testing.T) {}

func TestReadUrl(t *testing.T) {}

func BenchmarkToJSON(b *testing.B) {}

func BenchmarkToJson(b *testing.B) {}

// A test of how names are found has such fields on purpose.
type fields struct {
	UserName string `json:",case:ignore"`
	Username string `json:",case:ignore"`
}
