package sample

import "errors"

func greet(Name string, first, Last int) (Text string, err error) { // want `"Name" is only known in its function; start its name in lower case, as "name"` `"Last" is only known in its function; start its name in lower case, as "last"` `"Text" is only known in its function; start its name in lower case, as "text"`
	Greeting := "Hello"            // want `"Greeting" is only known in its function; start its name in lower case, as "greeting"`
	var Count, total = first, Last // want `"Count" is only known in its function; start its name in lower case, as "count"`
	const MaxItems = 3             // want `"MaxItems" is only known in its function; start its name in lower case, as "maxItems"`

	Reply, err := Greeting+Name, errors.New("none") // want `"Reply" is only known in its function; start its name in lower case, as "reply"`
	Reply, Next := Reply, Count                     // want `"Next" is only known in its function; start its name in lower case, as "next"`

	for Index := 0; Index < total; Index++ { // want `"Index" is only known in its function; start its name in lower case, as "index"`
		Reply := Reply // want `"Reply" is only known in its function; start its name in lower case, as "reply"`
		_ = Reply
	}

	for Key, Value := range map[string]int{} { // want `"Key" is only known in its function; start its name in lower case, as "key"` `"Value" is only known in its function; start its name in lower case, as "value"`
		_, _ = Key, Value
	}

	if Err := err; Err != nil { // want `"Err" is only known in its function; start its name in lower case, as "err"`
		return "", Err
	}

	switch Kind := any(Next).(type) { // want `"Kind" is only known in its function; start its name in lower case, as "kind"`
	case int:
		return "", errors.New(string(rune(Kind)))
	}

	select {
	case Item, ok := <-make(chan string): // want `"Item" is only known in its function; start its name in lower case, as "item"`
		return Item, errors.New(map[bool]string{ok: "open"}[ok])
	}

	func(Handler func(Name string)) { // want `"Handler" is only known in its function; start its name in lower case, as "handler"`
		type point struct{ X, Label int }

		Print := func(Values ...any) {} // want `"Print" is only known in its function; start its name in lower case` `"Values" is only known in its function; start its name in lower case, as "values"`
		Print(MaxItems, Handler, point{})
	}(nil)

	return
}

type store struct{}

func (Store *store) Save(Path string) {} // want `"Store" is only known in its function; start its name in lower case, as "store"` `"Path" is only known in its function; start its name in lower case, as "path"`

var process = func(Input []byte) (Output []byte) { return Input } // want `"Input" is only known in its function; start its name in lower case, as "input"` `"Output" is only known in its function; start its name in lower case, as "output"`

func initialisms(HTTPServer, UserId, IDs, URLsByName, SHA256Sum, API string) { // want `"HTTPServer" is only known in its function; start its name in lower case, as "httpServer"` `"UserId" is only known in its function; start its name in lower case, as "userId"` `"IDs" is only known in its function; start its name in lower case, as "ids"` `"URLsByName" is only known in its function; start its name in lower case, as "urlsByName"` `"SHA256Sum" is only known in its function; start its name in lower case, as "sha256Sum"` `"API" is only known in its function; start its name in lower case, as "api"`
	ID := 1              // want `"ID" is only known in its function; start its name in lower case, as "id"`
	Größe, ÄMTER := 2, 3 // want `"Größe" is only known in its function; start its name in lower case, as "größe"` `"ÄMTER" is only known in its function; start its name in lower case, as "ämter"`
	_, _, _ = ID, Größe, ÄMTER
}

// The language takes the name in lower case.

func taken(Type, Len, String, Nil int) {} // want `"Type" is only known in its function; start its name in lower case` `"Len" is only known in its function; start its name in lower case` `"String" is only known in its function; start its name in lower case` `"Nil" is only known in its function; start its name in lower case`

func generic[Element any](Items []Element) {} // want `"Items" is only known in its function; start its name in lower case, as "items"`
