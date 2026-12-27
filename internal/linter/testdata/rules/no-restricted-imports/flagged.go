package sample

import (
	"fmt"
	"log" // want `package "log" is disallowed by configuration`
)

func report(err error) {
	log.Println(fmt.Sprint(err))
}
