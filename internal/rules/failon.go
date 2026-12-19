package rules

// FailOn is the lowest severity that fails a check run.
type FailOn uint8

const (
	FailOnNever FailOn = iota
	FailOnError
	FailOnWarn
	FailOnInfo
)

// DefaultFailOn fails on errors and warnings, not on info diagnostics.
const DefaultFailOn = FailOnWarn

// ParseFailOn reads error, warn, info or never. ok is false for any other value.
func ParseFailOn(s string) (FailOn, bool) {
	switch s {
	case "error":
		return FailOnError, true
	case "warn":
		return FailOnWarn, true
	case "info":
		return FailOnInfo, true
	case "never":
		return FailOnNever, true
	default:
		return DefaultFailOn, false
	}
}

func (f FailOn) String() string {
	switch f {
	case FailOnError:
		return "error"
	case FailOnWarn:
		return "warn"
	case FailOnInfo:
		return "info"
	default:
		return "never"
	}
}

// Fails reports whether an unfixed issue with this severity fails the run.
func (f FailOn) Fails(severity Severity) bool {
	switch f {
	case FailOnError:
		return severity == SeverityError
	case FailOnWarn:
		return severity >= SeverityWarn
	case FailOnInfo:
		return true
	default:
		return false
	}
}

// Name returns error, warn or info.
func (s Severity) Name() string {
	switch s {
	case SeverityError:
		return "error"
	case SeverityInfo:
		return "info"
	default:
		return "warn"
	}
}
