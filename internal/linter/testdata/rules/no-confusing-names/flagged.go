package sample

func readURL(path string) error { return nil }

func readUrl(path string) error { return nil } // want `"readUrl" and "readURL" differ only in capital letters; give one of them another name`

// Each one after the first by name has an issue, wherever it is.

func ToJson() {} // want `"ToJson" and "ToJSON" differ only in capital letters; give one of them another name`

func ToJSON() {}

func ToJsON() {} // want `"ToJsON" and "ToJSON" differ only in capital letters; give one of them another name`

type client struct {
	UserID, UserName string
	UserId           string // want `"UserId" and "UserID" differ only in capital letters; give one of them another name`
	options          struct {
		maxSize int
		minSize int
		maxsize int // want `"maxsize" and "maxSize" differ only in capital letters; give one of them another name`
	}
}

func (c *client) GetID() string { return c.UserID }

func (c client) GetId() string { return c.UserId } // want `"GetId" and "GetID" differ only in capital letters; give one of them another name`

type list[T any] []T

func (l *list[T]) PushAll(items ...T) {}

func (l *(list[E])) Pushall(items ...E) {} // want `"Pushall" and "PushAll" differ only in capital letters; give one of them another name`

func (list[_]) pushAll() {}

func Map[T any](items []T) {} // want `"Map" and "MAp" differ only in capital letters; give one of them another name`

func MAp[
	T any,
](items []T) {
}

func parse() {
	type point struct{ lineNo, columnNo, lineno int } // want `"lineno" and "lineNo" differ only in capital letters; give one of them another name`

	_ = struct {
		aB, ab int // want `"ab" and "aB" differ only in capital letters; give one of them another name`
		Ab, AB int // want `"AB" and "Ab" differ only in capital letters; give one of them another name`
	}{}
}

// Its twin is in another file.

func openFile() {}
