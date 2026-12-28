// Copyright 2015 The Authors. All rights reserved.

//go:build linux && amd64

// Package sample reads the clock of the system. A file for one system starts with one of these lines:
//
//	//go:build linux
//	// +build linux
package sample

import "fmt"

// Print prints a line such as the one at the start of this file.
func Print() { fmt.Println("//go:build linux") }
