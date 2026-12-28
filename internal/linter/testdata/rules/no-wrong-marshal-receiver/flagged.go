package sample

import "encoding/json"

type level int

func (l *level) MarshalText() ([]byte, error) { return nil, nil } // want `MarshalText is only for pointers, so a value can be written without it; use a value receiver`

func (l level) UnmarshalText(text []byte) error { // want `UnmarshalText reads into a copy; use a pointer receiver`
	l = level(len(text))

	return nil
}

type user struct {
	name string
	age  int
}

func (u *user) MarshalJSON() ([]byte, error) { return nil, nil } // want `MarshalJSON is only for pointers, so a value can be written without it; use a value receiver`

func (u user) UnmarshalJSON(data []byte) error { // want `UnmarshalJSON reads into a copy; use a pointer receiver`
	return json.Unmarshal(data, &u.name)
}

func (u *user) MarshalYAML() (any, error) { return nil, nil } // want `MarshalYAML is only for pointers, so a value can be written without it; use a value receiver`

func (u user) UnmarshalYAML(decode func(any) error) error { // want `UnmarshalYAML reads into a copy; use a pointer receiver`
	return decode(&u)
}
