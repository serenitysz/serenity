// Package café has é and ß in its comments.
package coffee

import (
	_ "path/é"
	. "strings"
)

// É is another character than é.
const É = "é ß __"

const snake_case, _private, trailing_ = 1, 2, 3

type user struct {
	name string `json:"prénom"`
	_    int
}

func число(ñ int) int {
	_ = ToLower("é")

étiquette:
	for {
		break étiquette
	}

	return ñ
}

// A name that comes from another place is not one to change here.
func uses(e *élan) int {
	return größe + len(e.name) + uné
}

func (u user) set() user {
	u = user{name: "é"}
	return u
}
