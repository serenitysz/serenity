package sample

import (
	"bytes"
	"strings"
)

func none() {}

func one() int { return 1 }

func distinct() (int, string, error) { return 0, "", nil }

func named() (width, height int) { return 80, 24 }

// Two errors are told apart by their position, as in errors from close and write.
func errorPair() (error, error) { return nil, nil }

// The types end in the same name but differ.
func shapes() (int, *int, []int, map[string]int, <-chan int, chan<- int) {
	return 0, nil, nil, nil, nil, nil
}

func buffers() (*bytes.Reader, *strings.Reader) { return nil, nil }

func generic() (box[int], box[string]) { return box[int]{}, box[string]{} }
