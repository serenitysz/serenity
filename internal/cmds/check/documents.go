package check

import (
	"math/bits"
	"sync"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/rules"
)

// format writes a report as its issues arrive: open, then the issues in order, then close. The
// summary is known only at the end. Every function but issues is optional.
type format struct {
	// open and close append what comes before and after the issues.
	open  func(buf []byte) []byte
	close func(buf []byte) []byte
	// issues returns a function that appends one issue. Each goroutine has its own, for its
	// scratch state, and one src for all its formats.
	issues func(src *sourceFiles) issueAppender
	// complete fills in what only the order of the output tells, just before a chunk is written.
	complete func(c *chunk)
	// separated: every issue starts with a comma, which the first one drops.
	separated bool
}

// bytesPerIssue is what an issue takes in most formats: from 120 in concise to 750 in pretty with links.
const bytesPerIssue = 256

// sizeMargin: a new chunk has room for one part in as many more than its issues should take.
const sizeMargin = 8

type issueAppender func(c *chunk, issue *rules.Issue)

// chunk is a piece of output, rendered on any goroutine and written in order.
type chunk struct {
	buf      []byte
	ruleRefs []ruleRef // sarif only
}

// chunks recycles buffers, so a run needs only as many as are waiting to be written. They are
// kept by the number of bits in their count of issues: a few issues never hold a large buffer.
var chunks [bits.UintSize + 1]sync.Pool

// document is a format on its way to one destination.
type document struct {
	format
	out *output
	any bool // an issue was written
}

// documents writes a report in every requested format.
type documents struct {
	report *report
	docs   []*document
}

func newDocuments(rep *report, outs []*output) *documents {
	d := &documents{report: rep}

	for _, o := range outs {
		d.docs = append(d.docs, &document{format: newFormat(rep, o), out: o})
	}

	return d
}

func newFormat(rep *report, o *output) format {
	switch o.spec.format {
	case formatConcise:
		return conciseFormat(rep, o.links)
	case formatJSON:
		return jsonFormat(rep)
	case formatSARIF:
		return sarifFormat(rep)
	case formatGitHub:
		if o.spec.auto {
			return annotationsFormat(rep)
		}

		return githubFormat(rep)
	case formatMarkdown:
		return markdownFormat(rep, o)
	default:
		return prettyFormat(rep, o.spec.path != "", o.links)
	}
}

// newRenderer returns a goroutine's renderer. It appends the issues to one chunk per format,
// and the function it returns adds them to the report and writes the chunks.
func (d *documents) newRenderer() linter.Renderer {
	src := new(sourceFiles)
	appenders := make([]issueAppender, len(d.docs))
	size := make([]int, len(d.docs)) // of the issues so far in each format, which tells what the next take
	seen := 1

	for i, doc := range d.docs {
		appenders[i], size[i] = doc.issues(src), bytesPerIssue
	}

	return func(issues []rules.Issue, sources linter.Sources) func() error {
		src.use(sources)

		found := count(issues, d.report.failOn)
		rendered := make([]*chunk, len(appenders))
		pool := &chunks[bits.Len(uint(len(issues)))]

		for i, appendIssue := range appenders {
			c, ok := pool.Get().(*chunk)
			if !ok {
				c = &chunk{buf: make([]byte, 0, len(issues)*size[i]/seen*sizeMargin/(sizeMargin-1))}
			}

			c.buf, c.ruleRefs = c.buf[:0], c.ruleRefs[:0]

			for j := range issues {
				appendIssue(c, &issues[j])
			}

			rendered[i] = c
			size[i] += len(c.buf)
		}

		seen += len(issues)

		return func() error {
			d.report.add(found)

			for i, c := range rendered {
				if err := d.docs[i].write(c); err != nil {
					return err // @serenity-ignore no-unwrapped-errors: built by the exception constructors
				}

				pool.Put(c)
			}

			return nil
		}
	}
}

// close ends every document, once the report is complete.
func (d *documents) close() error {
	for _, doc := range d.docs {
		var buf []byte
		if doc.format.close != nil {
			buf = doc.format.close(nil)
		}

		if err := doc.writeBytes(buf); err != nil {
			return err // @serenity-ignore no-unwrapped-errors: built by the exception constructors
		}
	}

	return nil
}

func (d *document) write(c *chunk) error {
	if len(c.buf) == 0 {
		return nil
	}

	if d.complete != nil {
		d.complete(c)
	}

	buf := c.buf
	if d.separated && !d.any {
		buf = buf[1:]
	}

	d.any = true

	return d.writeBytes(buf)
}

// writeBytes writes buf, after the opening of the document when it is the first.
func (d *document) writeBytes(buf []byte) error {
	if !d.out.written {
		d.out.written = true

		if d.open != nil {
			buf = append(d.open(nil), buf...)
		}
	}

	if len(buf) == 0 {
		return nil
	}

	if _, err := d.out.w.Write(buf); err != nil {
		return exception.InternalError("could not write %s output to %s: %w", d.out.spec.format, d.out.name(), err)
	}

	return nil
}

// prettyOnStderr reports whether pretty output goes to stderr, where its footer belongs too.
func prettyOnStderr(outs []*output) bool {
	for _, o := range outs {
		if o.spec.format == formatPretty && o.spec.path == "" {
			return true
		}
	}

	return false
}
