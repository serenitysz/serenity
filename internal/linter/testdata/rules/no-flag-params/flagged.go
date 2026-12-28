package sample

import (
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"testing"
)

type user struct {
	id   int
	name string
}

type store struct {
	mu    sync.Mutex
	users []user
}

func withElse(users []user, short bool) { // want `parameter "short" chooses between two bodies of "withElse"; write a function for each`
	if short {
		for _, u := range users {
			fmt.Println(u.name)
		}
	} else {
		fmt.Println("all of them")
		fmt.Println(users)
	}
}

func withReturn(users []user, short bool) { // want `parameter "short" chooses between two bodies of "withReturn"; write a function for each`
	if short {
		for _, u := range users {
			fmt.Println(u.name)
		}

		return
	}

	for _, u := range users {
		fmt.Println(u.id, u.name)
	}
}

func opposite(users []user, all bool) error { // want `parameter "all" chooses between two bodies of "opposite"; write a function for each`
	if !all {
		first, last := users[0], users[len(users)-1]
		if first == last {
			return errors.New("only one user")
		}

		fmt.Println(first)

		return nil
	}

	for _, u := range users {
		if u.id == 0 {
			return errors.New("no id")
		}
	}

	return nil
}

func parens(a, b int, sum bool) { // want `parameter "sum" chooses between two bodies of "parens"; write a function for each`
	if !(sum) {
		a *= b
		fmt.Println(a)

		return
	}

	a += b
	fmt.Println(a)
}

func (s *store) method(name string, remove bool) { // want `parameter "remove" chooses between two bodies of "method"; write a function for each`
	if remove {
		s.mu.Lock()
		s.users = nil
		s.mu.Unlock()
	} else {
		s.mu.Lock()
		s.users = append(s.users, user{name: name})
		s.mu.Unlock()
	}
}

type box[T any] struct{ items []T }

func (b *box[T]) generic(item T, front bool) { // want `parameter "front" chooses between two bodies of "generic"; write a function for each`
	if front {
		all := []T{item}
		b.items = append(all, b.items...)

		return
	}

	b.items = append(b.items, item)
	fmt.Println(len(b.items))
}

func several(verbose, dry bool, names ...string) { // want `parameter "dry" chooses between two bodies of "several"; write a function for each`
	if dry {
		fmt.Println("nothing")
		fmt.Println("to do")
	} else {
		for _, name := range names {
			fmt.Println(name, verbose)
		}
	}
}

func elseIf(n int, strict bool) { // want `parameter "strict" chooses between two bodies of "elseIf"; write a function for each`
	if strict {
		n++
		fmt.Println(n)
	} else if n > 0 {
		fmt.Println("one")
	} else {
		fmt.Println("none")
	}
}

func helper(t *testing.T, err error, wantErr bool) { // want `parameter "wantErr" chooses between two bodies of "helper"; write a function for each`
	t.Helper()

	if wantErr {
		if err == nil {
			t.Log("no error")
			t.FailNow()
		}

		return
	}

	if err != nil {
		t.Log(err)
		t.FailNow()
	}
}

func choices(n int, wide bool) int { // want `parameter "wide" chooses between two bodies of "choices"; write a function for each`
	if wide {
		switch n {
		case 1:
			return 16
		}

		return 32
	}

	switch n {
	case 1:
		return 4
	}

	return 8
}

func wait(c chan int, block bool) { // want `parameter "block" chooses between two bodies of "wait"; write a function for each`
	if block {
		select {
		case <-c:
		}
	} else {
		c <- 1
		c <- 2
	}
}

func declares(list []int, up bool) { // want `parameter "up" chooses between two bodies of "declares"; write a function for each`
	n := len(list)

	if up {
		for i := 0; i < n; i++ {
			fmt.Println(list[i])
		}

		return
	}

	for i := n - 1; i >= 0; i-- {
		fmt.Println(list[i])
	}
}

func defers(s *store, clear bool) { // want `parameter "clear" chooses between two bodies of "defers"; write a function for each`
	defer s.mu.Unlock()

	if clear {
		s.mu.Lock()
		s.users = nil
	} else {
		s.mu.Lock()
		s.users = append(s.users, user{})
	}
}

// Each of these ends the function too.
func exits(code int, quiet bool) { // want `parameter "quiet" chooses between two bodies of "exits"; write a function for each`
	if quiet {
		os.Remove("a")
		os.Remove("b")
		os.Exit(code)
	}

	fmt.Println("bye")
	fmt.Println(code)
}

func panics(code int, quiet bool) { // want `parameter "quiet" chooses between two bodies of "panics"; write a function for each`
	if quiet {
		fmt.Println("a")
		fmt.Println("b")
		log.Panicln(code)
	}

	switch code {
	case 1:
		fmt.Println("one")
	}
}
