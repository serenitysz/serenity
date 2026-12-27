# Contributing

Thanks for your interest in contributing to Serenity.

This repository contains a Go linter and migration tool focused on
performance, correctness, and explicit configuration.

## Requirements

- Go >= 1.22
- Linux, macOS or Windows
- Git

## Development setup

```bash
git clone https://github.com/serenitysz/serenity.git
cd serenity
go mod download
```

## Running locally

```bash
go test ./...
go run .
```

## Code style

- Follow standard Go formatting (`gofmt`)
- Prefer explicit code over abstractions
- Avoid unnecessary allocations and reflection
- Keep logic simple and predictable

## Adding or modifying rules

- Each rule should be:
  - deterministic
  - fast (no unnecessary allocations)
  - well-scoped

- Migration logic must be explicit and reversible
- Avoid magic defaults

## Diagnostics and performance in CI

The performance job runs the base commit and your change on the Go standard library.

- **Diagnostics**: every diagnostic is compared by path, line, column, end column, rule and
  message. Any difference fails the job, and its summary lists what was added and removed.
  When your pull request is meant to change diagnostics, such as a rule fix or a new option,
  a maintainer adds the `changes-diagnostics` label. Re-run the failed jobs after that: the
  differences are then reported and do not fail the job.
- **Timing**: wall time, CPU time and peak memory are measured with 4 threads and with every
  thread of the machine. They only produce warnings, because shared runners are noisy.

To run the same comparison locally (Linux, Python 3.10 or later):

```bash
git worktree add --detach ../serenity-base origin/main
go build -C ../serenity-base -o /tmp/serenity-base .
go build -o /tmp/serenity-head .
python3 .github/ci/perf.py /tmp/serenity-base /tmp/serenity-head "$(go env GOROOT)/src" 5 \
  ../serenity-base/.github/ci/corpus.json .github/ci/corpus.json
```

A performance pull request reports these numbers for both thread counts. It must lower wall
time without raising CPU time or peak memory beyond noise.

## Commit messages

Use clear, concise commit messages.
Conventional Commits are recommended but not required.

Examples:

- `feat: add new rule for max params`
- `fix: handle empty revive config`
- `chore: update dependencies`

## Pull requests

- Keep PRs focused
- Avoid unrelated refactors
- Add tests when changing behavior
- Explain why the change is needed
