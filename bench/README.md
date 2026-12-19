# Benchmark

Serenity against [Revive](https://github.com/mgechev/revive) and
[golangci-lint](https://golangci-lint.run/) on real Go projects:

```sh
python3 bench/compare.py            # 10 rounds, 4 threads; writes bench/results.md and results.json
```

It needs Linux or macOS, Go and Python 3.9 or later. The first run builds the tools and downloads
the projects into `bench/.work/` (about 2 GB, mostly the Go build cache); later runs reuse them.

## What is pinned

| | |
|---|---|
| Go | 1.27.4, through `GOTOOLCHAIN`, whatever Go is installed |
| Revive | 1.17.1, default rules |
| golangci-lint | 2.16.0, default linters, no config file |
| Serenity | the checked-out commit, the `recommended` preset in `bench/config.json` |
| Projects | cobra 1.10.2, gin 1.12.0, caddy 2.11.9, from the Go module proxy and verified against the Go checksum database |
| Processors | 4: on Linux the benchmark and every process it starts are bound to 4 CPUs, so tools that start subprocesses (Revive and golangci-lint run `go list`) cannot use more; macOS has no CPU affinity, so only `GOMAXPROCS=4` applies there |
| Platform | the projects are linted as linux/amd64 everywhere, so build tags select the same files |

Variables that change how the tools behave (`GOGC`, `GOFLAGS`, `GODEBUG`, `SERENITY_*`,
`GOLANGCI_*`…) are cleared, and the Go build cache is private to the benchmark.

## Same benchmark, same work

Each tool must report exactly the issue counts in `expected.json` on each project, in every run.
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

Revive and golangci-lint load type information (they run `go list -export` and type-check the
code); Serenity's rules read the syntax tree only, so the tools do not do the same work.
