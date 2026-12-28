package sample

import (
	"example.com/api/client"
	"example.com/go-store"
	"example.com/kit.go"
)

// No name of this file is one of a package for sure: the first import can have the name of one here.

func connect() any {
	client, store, kit := 1, "", 2.0

	return []any{client, store, kit, api.New(), gostore.Open()}
}
