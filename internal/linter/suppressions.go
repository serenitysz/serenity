package linter

import (
	"bytes"
	"go/parser"
	"go/token"
	"slices"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/parallel"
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
	files, err := l.FilesWith(targets, rules.SuppressionMarker)
	if err != nil {
		return nil, err
	}

	found := make([]FileSuppressions, len(files))
	parallel.For(l.Workers, len(files), func(i int) { found[i] = l.fileSuppressions(files[i]) })

	return slices.DeleteFunc(found, func(file FileSuppressions) bool { return len(file.List) == 0 }), nil
}

func (l *Linter) fileSuppressions(src Source) FileSuppressions {
	out, fset := FileSuppressions{Path: src.Path}, token.NewFileSet()

	file, err := parser.ParseFile(fset, src.Path, src.Data, l.ParseMode)
	if err != nil {
		render.Warnf("%s  %s; the file was skipped", src.Path, rules.ParseErrorIssues(src.Path, err)[0].ArgStr1)
		return out
	}

	if found := rules.ParseSuppressions(file, fset, src.Data); found != nil {
		out.List = found.List
	}

	return out
}

// FilesWith returns the files that Run would lint for the same targets, in the order of its output, if
// they have one of the texts. The error can be about the configs of folders that it left out.
func (l *Linter) FilesWith(targets []string, texts ...string) (Sources, error) {
	folders, err := foldersOf(targets)
	if err != nil {
		return nil, err
	}

	workers := max(l.Workers, 1)
	r := l.newRun(workers, 0)
	r.reads = true

	words := make([][]byte, len(texts))
	for i, text := range texts {
		words[i] = []byte(text)
	}

	for range workers {
		go func() {
			for job := range r.jobs {
				job.sources = make(Sources, len(job.files))

				for i, path := range job.files {
					job.sources[i] = Source{Path: path, Data: readWith(words, job, path)}
				}

				close(job.done)
			}
		}()
	}

	go r.sendTargets(targets, folders)

	var (
		all Sources
		bad []*badConfig
	)

	for s := range r.order {
		if s.bad != nil {
			bad = append(bad, s.bad)
			continue
		}

		<-s.job.done

		files := s.job.sources
		if s.index+1 < len(s.job.starts) {
			files = files[:s.job.starts[s.index+1]]
		}

		for _, file := range files[s.job.starts[s.index]:] {
			if file.Data != nil {
				all = append(all, file)
			}
		}
	}

	return all, unchecked(bad)
}

// readWith returns the text of a file of a job that Run would lint, or nil when it has none of texts.
func readWith(texts [][]byte, job *packageJob, path string) []byte {
	if job.skips(path) {
		return nil
	}

	src, err := readfile.File(path)
	if err != nil {
		render.Warnf("%s  %s", path, exception.Message(err))
		return nil
	}

	found := slices.ContainsFunc(texts, func(text []byte) bool { return bytes.Contains(src, text) })
	if !found || !job.lintGenerated && isGenerated(src) {
		readfile.Free(src)
		return nil
	}

	return src
}
