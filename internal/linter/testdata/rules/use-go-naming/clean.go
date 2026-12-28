package sample

import (
	_ "example.com/driver_x"
	yaml_v3 "example.com/yaml"
)

type userStore struct {
	_      int
	_field int
	userId int
}

type service interface {
	get_name() string
	get_all()
}

var (
	type_   = 1
	len_    = 2
	range_  = 3
	string_ = "a"
	v1_2    = yaml_v3.Node
	TLS1_3  = 4
	X86_64  = 5
)

func use(func_ func()) {
	x := 1
	_ = x
	func_()
}

//export serenity_open
func serenity_open() {}

//export Serenity_close
func Serenity_close() {}
