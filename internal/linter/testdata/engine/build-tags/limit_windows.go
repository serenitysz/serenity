//go:build windows

package sample

var limit = 2 // want `replace variable "limit" with a constant`

func raise() {}
