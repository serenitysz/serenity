# Contributing

Thanks for your interest in contributing to Serenity.

This repository contains a Go linter focused on performance, correctness, and a
config that is easy to read.

## Requirements

- The Go version of `go.mod`, or a newer one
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

`internal/e2e` runs the real binary with the scripts in its `testdata`, one for each thing that a person can
do. After a change that is meant to alter what a command prints, `go test ./internal/e2e -update` writes them
again: read the difference.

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

- The name says what the rule wants: `no-` forbids something, `use-` asks for it, and `max-` and `min-` limit it.

A new rule needs:

1. An id at the end of the list in `internal/rules/rules.go`, and an entry in the file of its group,
   `internal/rules/registry_*.go`: its name, a sentence that says what to do, its message, its preset,
   its fixes, its settings, and wrong and right code. `serenity explain`, the JSON Schema, the table of
   the README and the documentation take what they say from there, and a test runs the rule on both
   examples.
2. The rule itself, in the folder of its group in `internal/rules/`, and a case in the `add`
   function of `internal/linter/map.go`.
3. Test files in `internal/linter/testdata/rules/<name>/`, with a `// want` comment on each line that
   has an issue. `go test ./internal/linter -run Golden -update` writes the files with the fixes.
4. A line in `.github/ci/corpus.json`, so that CI runs it on real code.
5. `go test ./internal/config ./internal/rules -update`, which writes `schema.json` and the table of the
   README again. Do it after any change to the keys of the config or to their descriptions too: CI
   fails when one of them is out of date.
6. When Revive or a linter of golangci-lint finds the same, its name in `Same` and its options in
   `internal/cmds/migrate`.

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

## The profile for the compiler

`go build` optimizes Serenity for `default.pgo`, a CPU profile of runs over the Go standard library with
the recommended rules and with every rule. Code that changed since then only loses a part of the gain, so
make it again before a release, on a machine that does nothing else:

```bash
go test ./internal/cmds/check -run '^$' -bench '^BenchmarkCheck$' -benchtime 30x -trimpath \
  -cpuprofile /tmp/cpu.pprof -o /dev/null
go tool pprof -proto -hide 'runtime[./]' -output default.pgo /tmp/cpu.pprof
```

The second command leaves out what the Go runtime does inside, which makes the file a third smaller.
Compare the result with a build without a profile, `go build -pgo=off`, before you commit it.

## Commit messages

Use clear, concise commit messages.
Conventional Commits are recommended but not required.

Examples:

- `feat: add new rule for max params`
- `fix: keep the comments of a parameter list`
- `chore: update dependencies`

## Pull requests

- Keep PRs focused
- Avoid unrelated refactors
- Add tests when changing behavior
- Explain why the change is needed
