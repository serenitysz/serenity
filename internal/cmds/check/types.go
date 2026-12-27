package check

type CheckOptions struct {
	Write       bool
	Unsafe      bool
	MaxFileSize int64
	ConfigPath  string
	FailOn      string
	Formats     []string
	// ForPeople is set by Run when the only output is the pretty one, on the terminal.
	ForPeople bool
}
