package sample

import (
	"io/fs"
	"os"
)

// One name for others and one for the package are usual.

func Close() error { return closeAll() }

func closeAll() error { return nil }

func CloseAll() error { return closeAll() }

type file struct {
	Name, name string
	fs.FileInfo
	fileInfo fs.FileInfo
}

func (f *file) Close() error { return f.close() }

func (f *file) close() error { return nil }

func (f *file) HTTPError() {}

func (f *file) httpError() {}

// Both are of the standard library: one of net/http and one of io/fs.

func (f *file) Readdir(count int) ([]fs.FileInfo, error) { return nil, nil }

func (f *file) ReadDir(n int) ([]os.DirEntry, error) { return nil, nil }

// They are of another type, or of none.

type folder struct{ NAme string }

func (f *folder) Httperror() {}

func Readdir(name string) {}

func FileInfo() {}

type fileinfo struct{}

// The others are no functions of the package.

const source = `
func filEInfo() {}
func FileINFO() {}
func (f *file) CLose() {}
`

/*
func FileINfo() {}
*/

var fILEInfo = func() {}

func use(fileInfo, fileINFO int, handler interface {
	Fileinfo()
	FileInFO()
}) (FILEInfo int) {
	return 0
}

func _() {}

func _() {}

func init() {}

func init() {}

// ReadLine is new.
func ReadLine() string { return "" }

// Readline is the same.
//
// Deprecated: it has another name now.
func Readline() string { return ReadLine() }

// ReadBytes is the old name, and the new one comes after it.
//
// Deprecated: use Readbytes.
func ReadBytes() []byte { return Readbytes() }

func Readbytes() []byte { return nil }

// OpenDir is deprecated in favour of Opendir, which is in another file.
func (f *file) OpenDir() {}

type options struct {
	UserID int // Deprecated: use UserId.
	UserId int

	// MaxSize is what Maxsize was called.
	//
	// Deprecated: use Maxsize.
	MaxSize int
	Maxsize int

	Minsize int
	MinSize int // DEPRECATED: use Minsize.
}

func über() {}

func Über() {}
