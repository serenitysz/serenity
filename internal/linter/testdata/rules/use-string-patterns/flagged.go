package sample

import (
	"errors"
	fail "errors"
	"fmt"
	format "fmt"

	"example.com/app/mail"
)

type logger struct{}

func (logger) Log(level int, text string) {}

type server struct{ log logger }

var errGone = errors.New("Gone") // want `the text for "errors.New" is not as agreed: start with a small letter`

func functions(name string) error {
	if name == "" {
		panic("Not allowed") // want `the text for "panic" has to match ^[a-z]`
	}

	_ = fmt.Errorf("Open %s", name)    // want `the text for "fmt.Errorf" is not as agreed: start with a small letter`
	_ = fmt.Errorf("open %s.", name)   // want `the text for "fmt.Errorf" must not match \.$`
	_ = fmt.Errorf("Open %s.", name)   // want `the text for "fmt.Errorf" is not as agreed: start with a small letter` `the text for "fmt.Errorf" must not match \.$`
	_ = fmt.Errorf(`Open %s`, name)    // want `the text for "fmt.Errorf" is not as agreed: start with a small letter`
	_ = fmt.Errorf("\x4fpen %s", name) // want `the text for "fmt.Errorf" is not as agreed: start with a small letter`
	_ = fmt.Errorf("")                 // want `the text for "fmt.Errorf" is not as agreed: start with a small letter`

	// The text of several literals is one text.
	_ = errors.New("Open " + "a") // want `the text for "errors.New" is not as agreed: start with a small letter`
	// want `the text for "fmt.Errorf" must not match \.$`
	_ = fmt.Errorf("open "+
		"a.", name)

	return errors.New("Last") // want `the text for "errors.New" is not as agreed: start with a small letter`
}

func forms() {
	_ = (errors.New)("Parens")                    // want `the text for "errors.New" is not as agreed: start with a small letter`
	_ = errors.New(("Parens"))                    // want `the text for "errors.New" is not as agreed: start with a small letter`
	defer panic("Deferred")                       // want `the text for "panic" has to match ^[a-z]`
	_ = []error{errors.New("In a list")}          // want `the text for "errors.New" is not as agreed: start with a small letter`
	_ = fmt.Errorf("a: %w", errors.New("Nested")) // want `the text for "errors.New" is not as agreed: start with a small letter`

	_ = func() error { return errors.New("In a function") } // want `the text for "errors.New" is not as agreed: start with a small letter`
}

// A package can have another name here, and the config can use both.
func otherNames() {
	_ = fail.New("Gone")      // want `the text for "errors.New" is not as agreed: start with a small letter`
	_ = format.Errorf("Gone") // want `the text for "fmt.Errorf" is not as agreed: start with a small letter`
}

func arguments(s server) {
	log := logger{}

	log.Log(1, "saved.")   // want `the text for "log.Log" must not match \.$`
	s.log.Log(1, "saved.") // want `the text for "log.Log" must not match \.$`
}

func fields() {
	mail.Send(mail.Message{Subject: "Hello."})                  // want `the text for "mail.Send" must not match \.$`
	mail.Send(&mail.Message{To: "a", Subject: "Hello."}, "b.")  // want `the text for "mail.Send" must not match \.$`
	mail.Send(struct{ Subject string }{Subject: "Hello" + "."}) // want `the text for "mail.Send" must not match \.$`
	mail.Send(mail.Message{
		To:      "a.",
		Subject: "Hello.", // want `the text for "mail.Send" must not match \.$`
	})
}
