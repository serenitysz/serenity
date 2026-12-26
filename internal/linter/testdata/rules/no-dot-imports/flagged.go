package sample

import . "strings" // want `dot import of package "strings" is not allowed`

import (
	. "fmt" // want `dot import of package "fmt" is not allowed`
)

func shout(text string) { Println(ToUpper(text)) }
