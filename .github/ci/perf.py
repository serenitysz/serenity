#!/usr/bin/env python3
"""Compares two serenity binaries on the same tree.

    perf.py <base binary> <head binary> <directory> <runs> <config>

Runs alternate between the binaries so that noise on a shared runner hits both alike. Each
round measures a cold run (empty cache: parsing and every rule) and a warm run (the cache
answers). CPU time and peak memory come from wait4, per process. The diagnostics of both
binaries are then compared rule by rule, which shows what a change does to real code.
Writes Markdown to $GITHUB_STEP_SUMMARY and warns when head is clearly slower.
"""
import collections
import json
import os
import statistics
import subprocess
import sys
import tempfile
import time

base_bin, head_bin, target, runs, config = sys.argv[1:6]
base_bin, head_bin, target, config = map(os.path.abspath, (base_bin, head_bin, target, config))
runs = int(runs)
summary = os.environ.get("GITHUB_STEP_SUMMARY", os.devnull)
SLOWER = 1.10  # warn when head needs 10% more CPU...
NOISE = 0.15  # ...and at least this many seconds more


def run(binary, cache, output=os.devnull):
    cmd = [binary, "check", "-c", config, "--max-issues", "0", "--fail-on", "never",
           "-f", "json=" + output, "./..."]
    env = dict(os.environ, SERENITY_CACHE_DIR=cache)
    start = time.perf_counter()
    proc = subprocess.Popen(cmd, cwd=target, env=env, stdout=subprocess.DEVNULL)
    _, status, usage = os.wait4(proc.pid, 0)
    wall = time.perf_counter() - start
    code = os.waitstatus_to_exitcode(status)
    if code not in (0, 1):
        sys.exit(f"::error title=perf::{binary} exited with {code}")
    return wall, usage.ru_utime + usage.ru_stime, usage.ru_maxrss / 1024


samples = {name: collections.defaultdict(list) for name in ("base", "head")}
with tempfile.TemporaryDirectory() as work:
    for i in range(runs):
        order = [("base", base_bin), ("head", head_bin)]
        for name, binary in order if i % 2 == 0 else reversed(order):
            cache = os.path.join(work, f"cache-{name}-{i}")
            for phase in ("cold", "warm"):
                for metric, value in zip(("wall", "cpu", "rss"), run(binary, cache)):
                    samples[name][phase, metric].append(value)

    counts = {}
    for name, binary in (("base", base_bin), ("head", head_bin)):
        out = os.path.join(work, name + ".json")
        run(binary, os.path.join(work, "diag-" + name), out)
        with open(out) as f:
            counts[name] = collections.Counter(d["rule"] for d in json.load(f)["diagnostics"])


def median(name, phase, metric):
    return statistics.median(samples[name][phase, metric])


rows, slower = [], []
units = {"wall": "s", "cpu": "s", "rss": "MB"}
for phase in ("cold", "warm"):
    for metric in ("wall", "cpu", "rss"):
        b, h = median("base", phase, metric), median("head", phase, metric)
        delta = (h - b) / b * 100 if b else 0
        fmt = "{:.0f}" if metric == "rss" else "{:.3f}"
        rows.append(f"| {phase} | {metric} ({units[metric]}) | {fmt.format(b)} | {fmt.format(h)} | {delta:+.1f}% |")
        if metric == "cpu" and h > b * SLOWER and h - b > NOISE:
            slower.append(f"{phase} CPU {b:.2f}s -> {h:.2f}s ({delta:+.0f}%)")

rules = sorted(set(counts["base"]) | set(counts["head"]))
changed = [(r, counts["base"][r], counts["head"][r]) for r in rules if counts["base"][r] != counts["head"][r]]

with open(summary, "a") as f:
    f.write(f"### Performance on `{target}`\n\nMedian of {runs} interleaved runs per binary.\n\n")
    f.write("| run | metric | base | head | change |\n|---|---|---|---|---|\n")
    f.write("\n".join(rows) + "\n\n")
    f.write(f"### Diagnostics on `{target}`\n\n")
    if changed:
        f.write("| rule | base | head | change |\n|---|---|---|---|\n")
        for rule, b, h in changed:
            f.write(f"| `{rule}` | {b} | {h} | {h - b:+d} |\n")
    else:
        f.write(f"Both binaries report the same {sum(counts['head'].values())} diagnostics, rule by rule.\n")

print("\n".join(rows))
for rule, b, h in changed:
    print(f"{rule}: {b} -> {h}")
for msg in slower:
    print(f"::warning title=perf::head is slower: {msg}")
