package check

type CheckOptions struct {
	Write       bool
	Unsafe      bool
	MaxFileSize int64
	ConfigPath  string
	FailOn      string
	Formats     []string
	// Changed and Since leave out the issues that were there before the changes: those of the branch,
	// or those since a commit.
	Changed bool
	Since   string
	// ForPeople is set by Run when the only output is the pretty one, on the terminal.
	ForPeople bool
}
