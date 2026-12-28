package other

import (
	"errors"
	"fmt"

	"example.com/app/mail"
)

type logger struct{}

func (logger) Log(level int, text string) {}

func (logger) Errorf(text string) error { return nil }

func (logger) New(text string) error { return nil }

func New(text string) error { return nil }

func right(name string) {
	_ = errors.New("gone")
	_ = fmt.Errorf("open %s: %w", name, errors.New("gone"))
	_ = errors.New("`quoted`")
	_ = errors.New("ends with a dot.")

	panic("not allowed")
}

// Nothing tells what these texts are.
func unknown(name string, code int) {
	const text = "Gone."

	_ = errors.New(text)
	_ = errors.New(name)
	_ = errors.New("Open " + name)
	_ = errors.New(name + "Open")
	_ = errors.New(string("Gone"))
	_ = errors.New(fmt.Sprint("Gone"))

	panic(errors.New("gone"))
}

func notTexts() {
	panic(1)
}

func notRunes() {
	panic('A')
}

// Other functions with the same name.
func otherFunctions(log logger, l logger) {
	_ = log.New("Gone")
	_ = log.Errorf("Gone.")
	_ = New("Gone")
	_ = loggers()[0].Errorf("Gone.")
	_ = (func(string) error)(nil)("Gone")

	l.Log(1, "Saved.")
}

func loggers() []logger { return nil }

func otherArguments(log logger, args ...any) {
	log.Log(1, "saved")
	log.Log(2)
	_ = fmt.Errorf("a %s", "Name.")
	_ = fmt.Errorf()
}

func otherFields(message mail.Message) {
	mail.Send(mail.Message{Subject: "Hello", Text: "Dear all."})
	mail.Send(mail.Message{"a", "Hello."})
	mail.Send(mail.Message{Subject: message.Subject})
	mail.Send(mail.Message{Text: "Dear all."})
	mail.Send(message)
	mail.Send("Hello.")
	mail.Send(map[string]string{"Subject": "Hello."})
	mail.Send(mail.New(mail.Message{Subject: "Hello."}))
}
