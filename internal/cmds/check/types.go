package check

type CheckOptions struct {
	Write       bool
	Unsafe      bool
	MaxFileSize int64
	ConfigPath  string
	FailOn      string
	Formats     []string
	// Changed, Since and Staged leave out the issues that were there before the changes: those of the
	// branch, those since a commit, or those that the next commit has.
	Changed bool
	Since   string
	Staged  bool
	// Again is the command that was typed, for the ones that the summary proposes.
	Again string
	// ForPeople is set by Run when the only output is the pretty one, on the terminal.
	ForPeople bool
}
