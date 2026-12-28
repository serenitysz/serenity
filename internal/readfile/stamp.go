package readfile

// Stamp tells a file from others, and from what it was before a change, without reading it.
type Stamp struct {
	Size int64
	// ModTime and ChangeTime are in Unix nanoseconds. A program can set the first one. Any change to the
	// file sets the second one to the time that it is.
	ModTime, ChangeTime int64
	Device, Inode       uint64
}
