package shop

import "github.com/golang/protobuf/ptypes/any"

// any is a package here.
type packed struct {
	value interface{}
	raw   *any.Any
}
