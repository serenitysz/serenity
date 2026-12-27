#!/usr/bin/env python3
"""Compares two serenity binaries on the same tree.

    perf.py [--allow-changes] <base binary> <head binary> <directory> <runs> <base config> <head config>

Each binary has a config of its own, since the format can change between them.

Every diagnostic of both binaries is compared: path, line, column, end column, rule and
message. Any difference fails the run, unless --allow-changes says that the change is meant;
it is reported either way.

Both are also timed, with 4 threads, like a GitHub-hosted runner, and with every thread of
the machine (once when that is the same). Runs alternate between the binaries so that noise
on a shared runner hits both alike. Each round measures a cold run (empty cache: parsing and
every rule) and a warm run (the cache answers). CPU time and peak memory come from wait4, per
process. The startup, which every command pays, is that of serenity --version. Timing only ever
warns: shared runners are too noisy to fail on it.

Writes Markdown to $GITHUB_STEP_SUMMARY.
"""
import argparse
import collections
import filecmp
import json
import os
import statistics
import subprocess
import sys
import tempfile
import time

SLOWER = 1.10  # warn when head needs 10% more CPU...
NOISE = 0.15  # ...and at least this many seconds more
STARTUPS = 200  # runs of serenity --version per binary, a few milliseconds each
STARTUP_SLOWER = 0.3  # warn when head takes this many milliseconds more to start
RUNNER_THREADS = 4
EXAMPLES = 5  # added and removed diagnostics shown per rule
MESSAGE_LIMIT = 160
FIELDS = ("path", "line", "column", "endColumn", "rule", "message")
BINARIES = ("base", "head")

parser = argparse.ArgumentParser()
parser.add_argument("--allow-changes", action="store_true", help="report changed diagnostics without failing")
for name in ("base", "head", "target"):
    parser.add_argument(name, type=os.path.abspath)
parser.add_argument("runs", type=int)
for name in ("base_config", "head_config"):
    parser.add_argument(name, type=os.path.abspath)
args = parser.parse_args()
paths = {"base": args.base, "head": args.head}
configs = {"base": args.base_config, "head": args.head_config}


def start(name, cache, threads, output=os.devnull):
    cmd = [paths[name], "check", "-c", configs[name], "--max-issues", "0", "--fail-on", "never",
           "-f", "json=" + output, "./..."]
    env = dict(os.environ, SERENITY_CACHE_DIR=cache, GOMAXPROCS=str(threads))
    return subprocess.Popen(cmd, cwd=args.target, env=env, stdout=subprocess.DEVNULL)


def finish(name, proc):
    _, status, usage = os.wait4(proc.pid, 0)
    proc.returncode = os.waitstatus_to_exitcode(status)
    if proc.returncode not in (0, 1):
        sys.exit(f"::error title=perf::{name} exited with {proc.returncode}")
    return usage


def measure(name, cache, threads):
    begin = time.perf_counter()
    usage = finish(name, start(name, cache, threads))
    return time.perf_counter() - begin, usage.ru_utime + usage.ru_stime, usage.ru_maxrss / 1024


def read_diagnostics(path):
    """Returns a file's diagnostics as a multiset, so repeated ones count."""
    with open(path, encoding="utf-8") as f:
        return collections.Counter(tuple(d.get(k) for k in FIELDS) for d in json.load(f)["diagnostics"])


def compare_diagnostics(work, cpus):
    """Returns the number of head diagnostics, then those added and removed since base."""
    out = {name: os.path.join(work, name + ".json") for name in BINARIES}
    # Not timed, so both run at once.
    procs = [(name, start(name, os.path.join(work, "diag-" + name), cpus, out[name])) for name in BINARIES]
    for name, proc in procs:
        finish(name, proc)

    head = read_diagnostics(out["head"])
    # Equal bytes are equal diagnostics. Different bytes may not be: the version or the order
    # of the members can change.
    base = head if filecmp.cmp(out["base"], out["head"], shallow=False) else read_diagnostics(out["base"])
    for name, found in (("base", base), ("head", head)):
        if not found:
            sys.exit(f"::error title=perf::{name} reported no diagnostics on {args.target}: the run is broken")
    return head.total(), head - base, base - head


def by_rule(diagnostics):
    groups = collections.defaultdict(list)
    for diagnostic in sorted(diagnostics.elements(), key=lambda d: tuple((v is not None, v) for v in d)):
        groups[diagnostic[FIELDS.index("rule")]].append(diagnostic)
    return groups


def example(sign, diagnostic):
    path, line, column, end, _, message = diagnostic
    span = f"{column}-{end}" if end is not None else str(column)
    message = " ".join(message.replace("`", "'").split())
    if len(message) > MESSAGE_LIMIT:
        message = message[:MESSAGE_LIMIT] + "..."
    return f"{sign} {path}:{line}:{span} {message}"


def diagnostics_report(total, added, removed):
    lines = [f"### Diagnostics on `{args.target}`", ""]
    if not added and not removed:
        return lines + [f"Both binaries report the same {total} diagnostics."]

    if args.allow_changes:
        lines += ["The diagnostics changed. Reported, not failed.", ""]
    else:
        lines += ["**The diagnostics changed.** If that is the point of this pull request, add the",
                  "`changes-diagnostics` label and re-run the failed jobs.", ""]

    groups = {"+": by_rule(added), "-": by_rule(removed)}
    rules = sorted(set(groups["+"]) | set(groups["-"]))
    lines += ["| rule | added | removed |", "|---|---|---|"]
    lines += [f"| `{r}` | {len(groups['+'].get(r, ()))} | {len(groups['-'].get(r, ()))} |" for r in rules]
    for rule in rules:
        lines += ["", f"`{rule}`", "", "```diff"]
        for sign in "-+":
            found = groups[sign].get(rule, ())
            lines += [example(sign, d) for d in found[:EXAMPLES]]
            if len(found) > EXAMPLES:
                lines.append(f"{sign} ... and {len(found) - EXAMPLES} more")
        lines.append("```")
    return lines


def time_binaries(work, threads):
    """Returns the table rows for one thread count and a warning for each slower phase."""
    samples = collections.defaultdict(list)
    for i in range(args.runs):
        for name in BINARIES if i % 2 == 0 else reversed(BINARIES):
            cache = os.path.join(work, f"cache-{name}-{threads}-{i}")
            for phase in ("cold", "warm"):
                for metric, value in zip(("wall", "cpu", "rss"), measure(name, cache, threads)):
                    samples[name, phase, metric].append(value)

    rows, slower = [], []
    for phase in ("cold", "warm"):
        for metric, unit in (("wall", "s"), ("cpu", "s"), ("rss", "MB")):
            b, h = (statistics.median(samples[name, phase, metric]) for name in BINARIES)
            delta = (h - b) / b * 100 if b else 0
            digits = 0 if metric == "rss" else 3
            rows.append(f"| {threads} | {phase} | {metric} ({unit}) | {b:.{digits}f} | {h:.{digits}f} | {delta:+.1f}% |")
            if metric == "cpu" and h > b * SLOWER and h - b > NOISE:
                slower.append(f"{phase} CPU with {threads} threads {b:.2f}s -> {h:.2f}s ({delta:+.0f}%)")
    return rows, slower


def time_startup():
    """Returns the table row for the startup and a warning when it is slower."""
    samples = collections.defaultdict(list)
    for i in range(STARTUPS):
        for name in BINARIES if i % 2 == 0 else reversed(BINARIES):
            begin = time.perf_counter()
            subprocess.run([paths[name], "--version"], stdout=subprocess.DEVNULL, check=True)
            samples[name].append((time.perf_counter() - begin) * 1000)

    b, h = (statistics.median(samples[name]) for name in BINARIES)
    row = f"| - | startup | wall (ms) | {b:.2f} | {h:.2f} | {(h - b) / b * 100:+.1f}% |"
    return row, [f"startup {b:.2f}ms -> {h:.2f}ms"] if h - b > STARTUP_SLOWER else []


def main():
    cpus = len(os.sched_getaffinity(0))
    row, slower = time_startup()
    rows = [row]
    with tempfile.TemporaryDirectory() as work:
        # Timing comes first: a child's peak memory starts at this process's own, which stays
        # small only until the diagnostics are loaded.
        for threads in sorted({min(RUNNER_THREADS, cpus), cpus}):
            measured, warnings = time_binaries(work, threads)
            rows += measured
            slower += warnings
        total, added, removed = compare_diagnostics(work, cpus)

    lines = diagnostics_report(total, added, removed)
    lines += ["", f"### Performance on `{args.target}`", "",
              f"Median of {args.runs} interleaved runs per binary. This machine has {cpus} threads.", "",
              "| threads | run | metric | base | head | change |", "|---|---|---|---|---|---|", *rows, ""]
    report = "\n".join(lines)
    print(report)
    if summary := os.environ.get("GITHUB_STEP_SUMMARY"):
        with open(summary, "a", encoding="utf-8") as f:
            f.write(report + "\n")

    for warning in slower:
        print(f"::warning title=perf::head is slower: {warning}")
    if added or removed:
        level = "notice" if args.allow_changes else "error"
        print(f"::{level} title=diagnostics::{added.total()} added, {removed.total()} removed; see the step summary")
        if not args.allow_changes:
            sys.exit(1)


main()
