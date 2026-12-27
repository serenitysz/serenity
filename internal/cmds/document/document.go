// Package document writes what a command answers, as text for people or as JSON for scripts.
package document

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/serenitysz/serenity/internal/cmds/check"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
)

// The values of --format.
const (
	Pretty = "pretty"
	JSON   = "json"
)

// Document is an answer: its fields in JSON, or what it prints.
type Document interface{ Print(s render.Screen) }

// Write writes what command returns to w. In JSON, which indent is for, an error leaves a document
// too, as in serenity check.
func Write(w io.Writer, format, indent string, command func() (Document, error)) error {
	if format != Pretty && format != JSON {
		return exception.WithHint(exception.CommandError("unknown output format %q", format), "use pretty or json")
	}

	doc, err := command()
	if err != nil {
		if format == JSON {
			_ = check.WriteJSONError(w, err)
		}

		return err // @serenity-ignore no-unwrapped-errors: already a CLI error, with its kind and context
	}

	var b bytes.Buffer

	if format == JSON {
		out := json.NewEncoder(&b)
		out.SetIndent("", indent)
		out.SetEscapeHTML(false)
		err = out.Encode(doc)
	} else {
		doc.Print(render.ScreenOn(&b, w))
	}

	if err == nil {
		_, err = w.Write(b.Bytes())
	}

	if err != nil {
		return exception.InternalError("could not write the output: %w", err)
	}

	return nil
}
