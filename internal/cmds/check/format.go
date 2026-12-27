package check

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/suggest"
)

type outputFormat uint8

const (
	formatPretty outputFormat = iota
	formatConcise
	formatJSON
	formatSARIF
	formatGitHub
)

const formatEnv = "SERENITY_FORMAT"

var formatNames = [...]string{
	formatPretty:  "pretty",
	formatConcise: "concise",
	formatJSON:    "json",
	formatSARIF:   "sarif",
	formatGitHub:  "github",
}

func (f outputFormat) String() string {
	return formatNames[f]
}

// isMachine reports whether the format writes to stdout and replaces the human footer.
func (f outputFormat) isMachine() bool {
	return f != formatPretty
}

// carriesErrors reports whether the format can describe a failed run in its own document.
func (f outputFormat) carriesErrors() bool {
	return f == formatJSON || f == formatSARIF
}

// outputSpec is one --format value: a format and an optional file. An empty path means the
// format's default stream: stderr for pretty, stdout for every other format.
type outputSpec struct {
	path   string
	format outputFormat
}

func parseFormat(name string) (outputFormat, bool) {
	for i, n := range formatNames {
		if n == name {
			return outputFormat(i), true
		}
	}

	return 0, false
}

// resolveOutputs reads --format values, falling back to SERENITY_FORMAT and then to pretty.
func resolveOutputs(flags []string) ([]outputSpec, error) {
	values := flags
	source := "--format"

	if len(values) == 0 {
		if env := strings.TrimSpace(os.Getenv(formatEnv)); env != "" {
			values = []string{env}
			source = formatEnv
		}
	}

	return parseOutputs(values, source)
}

func parseOutputs(values []string, source string) ([]outputSpec, error) {
	specs := make([]outputSpec, 0, len(values))

	for _, value := range values {
		for item := range strings.SplitSeq(value, ",") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}

			spec, err := parseOutputSpec(item, source)
			if err != nil {
				return nil, err
			}

			specs = append(specs, spec)
		}
	}

	if len(specs) == 0 {
		return []outputSpec{{format: formatPretty}}, nil
	}

	if err := validateOutputs(specs, source); err != nil {
		return nil, err
	}

	return specs, nil
}

func parseOutputSpec(item, source string) (outputSpec, error) {
	name, path, hasPath := strings.Cut(item, "=")
	name = strings.ToLower(strings.TrimSpace(name))
	path = strings.TrimSpace(path)

	format, ok := parseFormat(name)
	if !ok {
		return outputSpec{}, exception.WithHint(
			exception.CommandError("unknown output format %q in %s", name, source),
			suggest.Hint(name, formatNames[:]...)+"; add =<file> to write a format to a file",
		)
	}

	if hasPath && strings.EqualFold(filepath.Ext(path), ".go") {
		return outputSpec{}, exception.WithHint(
			exception.CommandError("output file %q in %s is a Go source file", path, source),
			"write "+name+" to a file such as serenity."+fileExtension(format)+"; Serenity never overwrites .go files",
		)
	}

	if hasPath && path == "" {
		return outputSpec{}, exception.WithHint(
			exception.CommandError("output format %q in %s has an empty file path", name, source),
			"write "+name+"=<file>, or drop the = to use the default stream",
		)
	}

	return outputSpec{format: format, path: path}, nil
}

func validateOutputs(specs []outputSpec, source string) error {
	var stdout, stderr string
	files := make(map[string]struct{}, len(specs))

	for _, spec := range specs {
		if spec.path != "" {
			if _, dup := files[spec.path]; dup {
				return exception.CommandError("two output formats in %s write to the same file %q", source, spec.path)
			}

			files[spec.path] = struct{}{}
			continue
		}

		if !spec.format.isMachine() {
			if stderr != "" {
				return exception.CommandError("pretty output is requested twice in %s", source)
			}

			stderr = spec.format.String()
			continue
		}

		if stdout != "" {
			return exception.WithHint(
				exception.CommandError("%s and %s both write to stdout", stdout, spec.format),
				"send one of them to a file, for example --format "+spec.format.String()+"=serenity."+fileExtension(spec.format),
			)
		}

		stdout = spec.format.String()
	}

	return nil
}

func fileExtension(f outputFormat) string {
	switch f {
	case formatJSON:
		return "json"
	case formatSARIF:
		return "sarif"
	default:
		return "txt"
	}
}
