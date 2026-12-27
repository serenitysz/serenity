package linter

import (
	"bytes"
	"go/parser"
	"go/token"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/readfile"
	"github.com/serenitysz/serenity/internal/render"
	"github.com/serenitysz/serenity/internal/rules"
)

// FileSuppressions are the suppressions in the comments of a file.
type FileSuppressions struct {
	Path string
	List []rules.Suppression
}

// Suppressions returns the suppressions in the files that Run would lint for the same targets, in
// the order of its output. It does not run any rule, and only parses the files that have some.
func (l *Linter) Suppressions(targets []string) ([]FileSuppressions, error) {
	dirs, err := areDirs(targets)
	if err != nil {
		return nil, err
	}

	workers := max(l.Workers, 1)
	r := &run{
		l:     l,
		jobs:  make(chan *packageJob, workers*jobsPerWorker),
		order: make(chan segment, segmentsAhead),
		first: newFirstIssues(0),
	}
	r.settled.L = &r.mu

	for range workers {
		go func() {
			var buf []byte

			for job := range r.jobs {
				job.suppressions = make([]FileSuppressions, len(job.files))
				for i, path := range job.files {
					job.suppressions[i], buf = l.fileSuppressions(path, buf)
				}

				close(job.done)
			}
		}()
	}

	go r.sendTargets(targets, dirs)

	var all []FileSuppressions

	for s := range r.order {
		<-s.job.done

		files := s.job.suppressions
		if s.index+1 < len(s.job.starts) {
			files = files[:s.job.starts[s.index+1]]
		}

		for _, file := range files[s.job.starts[s.index]:] {
			if len(file.List) > 0 {
				all = append(all, file)
			}
		}
	}

	return all, nil
}

// fileSuppressions reads the suppressions of one file, in the memory of buf, which it returns for
// the next one. A file that Run skips has none.
func (l *Linter) fileSuppressions(path string, buf []byte) (FileSuppressions, []byte) {
	out := FileSuppressions{Path: path}

	if l.skipsFile(path) {
		return out, buf
	}

	src, err := readfile.Into(buf[:0], path)
	if err != nil {
		render.Warnf("%s  %s", path, exception.Message(err))
		return out, buf
	}

	if !bytes.Contains(src, suppressionMarker) || !l.lintGenerated && isGenerated(src) {
		return out, src
	}

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, path, src, l.ParseMode)
	if err != nil {
		render.Warnf("%s  %s; the file was skipped", path, rules.ParseErrorIssues(path, err)[0].ArgStr1)
		return out, src
	}

	if found := rules.ParseSuppressions(file, fset, src); found != nil {
		out.List = found.List
	}

	return out, src
}
