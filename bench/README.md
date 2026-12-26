# Benchmark

Serenity against [Revive](https://github.com/mgechev/revive) and
[golangci-lint](https://golangci-lint.run/) on real Go projects:

```sh
python3 bench/compare.py                       # both suites, 10 rounds, 4 threads
python3 bench/compare.py --suite same-rules    # one suite
```

It writes `bench/results.md` and `results.json`.

It needs Linux or macOS, Go and Python 3.9 or later. The first run builds the tools and downloads
the projects into `bench/.work/` (about 2 GB, mostly the Go build cache); later runs reuse them.

## Two suites

The tools do not ship the same rules, so the benchmark compares them two ways.

**defaults** runs each tool as it ships: Serenity's `recommended` preset (`bench/config.json`),
Revive's default rules and golangci-lint's default linters. This is what a team gets without
configuring anything, but the tools do different work: golangci-lint's default linters
(errcheck, govet, ineffassign, staticcheck, unused) type-check the code, and Revive's defaults
are other rules than Serenity's.

**same-rules** runs the same seven rules in all three tools: the Serenity rules that Revive
implements, configured alike (`bench/same-rules/`).

| Serenity | Revive | setting |
|---|---|---|
| `no-dot-imports` | `dot-imports` | |
| `context-first-param` | `context-as-argument` | |
| `max-params` | `argument-limit` | 5 |
| `no-magic-numbers` | `add-constant` | `0` and `1` allowed; Revive's check of repeated strings off |
| `no-defer-in-loop` | `defer` | loops only |
| `no-bare-returns` | `bare-return` | |
| `max-func-lines` | `function-length` | 20 lines, no statement limit |

golangci-lint runs them through its Revive linter, the only way it can run these rules. No tool
lints generated files: Serenity and golangci-lint (`generated: strict`) skip those with a
`// Code generated ... DO NOT EDIT.` line before the package clause, Revive those with it
anywhere. The rules are equivalent, not identical: they
count function lines slightly differently, and Revive skips every `var` declaration where
Serenity only skips constants, so the issue counts are close but not equal.

## What is pinned

| | |
|---|---|
| Go | 1.27.4, through `GOTOOLCHAIN`, whatever Go is installed |
| Revive | 1.17.1: default rules, or `same-rules/revive.toml` |
| golangci-lint | 2.16.0: default linters with no config file, or `same-rules/golangci.yml` |
| Serenity | the checked-out commit: the `recommended` preset in `config.json`, or `same-rules/serenity.json` |
| Projects | cobra 1.10.2, gin 1.12.0, caddy 2.11.9, from the Go module proxy and verified against the Go checksum database |
| Processors | 4: on Linux the benchmark and every process it starts are bound to 4 CPUs, so tools that start subprocesses (Revive and golangci-lint run `go list`) cannot use more; macOS has no CPU affinity, so only `GOMAXPROCS=4` applies there |
| Platform | the projects are linted as linux/amd64 everywhere, so build tags select the same files |

Variables that change how the tools behave (`GOGC`, `GOFLAGS`, `GODEBUG`, `SERENITY_*`,
`GOLANGCI_*`…) are cleared, and the Go build cache is private to the benchmark.

## Same benchmark, same work

Each tool must report exactly the issue counts in `expected.json` on each project of each suite,
in every run.
If they differ, the tools, the projects or Serenity's rules are not the published ones, and
`compare.py` refuses the result. After changing Serenity's rules, record the new counts with
`--update-expected`.

## What changes between machines

Seconds depend on the processor, so a faster or slower machine measures different times. The
ratios between the tools carry over, and peak memory moves little at a fixed thread count. The
figures on the website come from the [Benchmark workflow](../.github/workflows/benchmark.yml) on a
GitHub-hosted runner, which anyone can run again; its summary and raw data stay with the run.

## How it measures

Each round runs every tool on every project in a shuffled order. A first run starts with an
empty tool cache; a repeat run reuses it (Revive has no cache). A warm-up round is discarded and
medians are reported. Wall time comes from the clock; CPU time and peak memory from `wait4`,
including the processes a tool starts, such as the `go list` that golangci-lint runs.

Even with the same rules, golangci-lint loads the packages through `go list` before linting.
Serenity's rules read the syntax tree only, as Revive's do, so same-rules mostly measures how
fast each tool parses and walks the code.
