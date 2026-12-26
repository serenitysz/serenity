package linter

import "github.com/serenitysz/serenity/internal/rules"

// ProcessPath returns the issues of a run over one target, in output order.
func (l *Linter) ProcessPath(target string) ([]rules.Issue, error) {
	return l.collect(target)
}

func (l *Linter) collect(targets ...string) ([]rules.Issue, error) {
	var all []rules.Issue

	err := l.Run(targets, func() Renderer {
		return func(issues []rules.Issue, _ Sources) func() error {
			kept := append([]rules.Issue(nil), issues...)

			return func() error {
				all = append(all, kept...)
				return nil
			}
		}
	})

	return all, err
}
