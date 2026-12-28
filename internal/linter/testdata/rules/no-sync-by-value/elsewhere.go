package sample

import "sync"

type elsewhere struct {
	wait *sync.WaitGroup
	cond sync.Cond
}
