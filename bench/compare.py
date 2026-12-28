#!/usr/bin/env python3
"""Benchmarks Serenity against Revive and golangci-lint on real Go projects.

    python3 bench/compare.py [--rounds 10] [--threads 4] [--suite all] [--workdir bench/.work]

Three suites, each run on every project:

- defaults: each tool as it ships: Serenity's recommended preset, Revive's default rules and
  golangci-lint's default linters, which type-check the code. The tools do different work.
- same-rules: Revive's default rules in all three: golangci-lint has them in its Revive linter,
  and Serenity has what `serenity migrate` makes of Revive's config (bench/same-rules/).
- all-rules: the same with every rule that both have and that needs no choice (bench/all-rules/).

Everything that decides the result is pinned, so anyone can run the same benchmark:

- the Go toolchain (GOTOOLCHAIN), Revive and golangci-lint versions;
- the projects, downloaded at fixed versions through the Go module proxy, whose checksums
  the Go checksum database verifies, so every machine lints the same bytes;
- the processor count: on Linux the benchmark and every process it starts are bound to N CPUs
  (affinity), so a tool cannot use more cores by starting subprocesses, as Revive and
  golangci-lint do with `go list`; elsewhere only GOMAXPROCS applies. The target platform
  (linux/amd64, so build tags pick the same files on macOS), each suite's rules, a private Go
  build cache, and an environment cleared of variables that change the tools' behavior.

Absolute times depend on the hardware; the ratios between tools are what carries over.
To prove that a run did the same work, the number of issues each tool reports on each
project in each suite must equal bench/expected.json; otherwise the run is rejected.

Each round runs every tool on every project of every suite in a shuffled order (fixed seed): a first run
with an empty tool cache, then a repeat run that reuses it. One warm-up round is discarded.
CPU time and peak memory come from wait4 and include the processes a tool starts.
Requires Linux or macOS, Go and Python 3.9+. Writes results.json and results.md.
"""
import argparse
import json
import os
import platform
import random
import re
import shutil
import statistics
import subprocess
import sys
import tempfile
import time

GO = "go1.27.4"
REVIVE = ("github.com/mgechev/revive", "v1.17.1")
GOLANGCI = ("github.com/golangci/golangci-lint/v2/cmd/golangci-lint", "v2.16.0")
CORPORA = {
    "cobra": "github.com/spf13/cobra@v1.10.2",
    "gin": "github.com/gin-gonic/gin@v1.12.0",
    "caddy": "github.com/caddyserver/caddy/v2@v2.11.9",
}
TOOLS = ["serenity", "revive", "golangci-lint"]
PHASES = ["first", "repeat"]

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)

SUITES = {
    "defaults": "each tool's default rules",
    "same-rules": "the 23 default rules of Revive in every tool (bench/same-rules/)",
    "all-rules": "90 rules of Revive in every tool (bench/all-rules/)",
}

# Variables that would change what a tool does or how its runtime behaves.
CLEARED = ("GOGC", "GOMEMLIMIT", "GODEBUG", "GOFLAGS", "GOWORK", "GOAMD64", "CGO_ENABLED", "GOOS", "GOARCH")
CLEARED_PREFIXES = ("SERENITY_", "GOLANGCI_", "REVIVE_")

# The start of an issue. Its text can have line breaks, when it quotes a string of the code.
ISSUE = re.compile(rb"[^\s:]+\.go:\d+:")


def die(msg):
    sys.exit(f"compare.py: {msg}")


def environment(threads, gocache):
    env = {k: v for k, v in os.environ.items() if k not in CLEARED and not k.startswith(CLEARED_PREFIXES)}
    env.update(GOTOOLCHAIN=GO, GOMAXPROCS=str(threads), GOCACHE=gocache, GOFLAGS="-mod=mod", NO_COLOR="1")
    return env


def targeting_linux(env):
    """The environment for the linted projects: linux/amd64 on every machine."""
    return dict(env, GOOS="linux", GOARCH="amd64", CGO_ENABLED="0")


def sh(cmd, env, cwd=None, capture=False):
    result = subprocess.run(cmd, env=env, cwd=cwd, text=True, capture_output=capture)
    if result.returncode != 0:
        die(f"{' '.join(cmd)} failed:\n{result.stderr if capture else ''}")
    return result.stdout if capture else None


def prepare(work, env):
    """Builds the tools and downloads the projects. Reuses what an earlier run prepared."""
    bin_dir = os.path.join(work, "bin")
    os.makedirs(bin_dir, exist_ok=True)
    build_env = dict(env, GOBIN=bin_dir, GOFLAGS="")
    lint_env = targeting_linux(env)

    for module, version in (REVIVE, GOLANGCI):
        name = os.path.basename(module)
        if not os.path.exists(os.path.join(bin_dir, name + "-" + version)):
            print(f"building {name} {version}", flush=True)
            sh(["go", "install", f"{module}@{version}"], build_env)
            os.replace(os.path.join(bin_dir, name), os.path.join(bin_dir, name + "-" + version))

    print("building serenity from", ROOT, flush=True)
    sh(["go", "build", "-trimpath", "-o", os.path.join(bin_dir, "serenity"), "."], build_env, cwd=ROOT)

    corpora = {}
    for name, module in CORPORA.items():
        dest = os.path.join(work, "corpus", name)
        if not os.path.exists(os.path.join(dest, ".prepared")):
            print(f"downloading {module}", flush=True)
            src = json.loads(sh(["go", "mod", "download", "-json", module], env, capture=True))["Dir"]
            shutil.rmtree(dest, ignore_errors=True)
            shutil.copytree(src, dest)
            for d, _, files in os.walk(dest):
                os.chmod(d, 0o755)
                for f in files:
                    os.chmod(os.path.join(d, f), 0o644)
            sh(["go", "mod", "download"], lint_env, cwd=dest)
            open(os.path.join(dest, ".prepared"), "w").close()
        # Type-checking linters compile dependencies into GOCACHE: fill it before measuring,
        # so no tool pays for it inside a measured run.
        sh(["go", "vet", "./..."], lint_env, cwd=dest)
        corpora[name] = dest

    return {
        "serenity": os.path.join(bin_dir, "serenity"),
        "revive": os.path.join(bin_dir, "revive-" + REVIVE[1]),
        "golangci-lint": os.path.join(bin_dir, "golangci-lint-" + GOLANGCI[1]),
    }, corpora


def command(suite, tool, binary, cache):
    """A tool with the suite's rules, reporting every issue on one line."""
    own = suite == "defaults"
    if tool == "serenity":
        config = os.path.join(HERE, "config.json" if own else suite + "/serenity.json")
        return [binary, "check", "-c", config, "--max-issues", "0", "--fail-on", "never", "-f", "concise",
                "./..."], {"SERENITY_CACHE_DIR": cache}
    if tool == "revive":
        config = [] if own else ["-config", os.path.join(HERE, suite, "revive.toml")]
        return [binary, *config, "./..."], {}
    config = ["--no-config"] if own else ["-c", os.path.join(HERE, suite, "golangci.yml")]
    return [binary, "run", *config, "--max-issues-per-linter=0", "--max-same-issues=0",
            "--output.text.print-issued-lines=false", "--show-stats=false", "./..."], {"GOLANGCI_LINT_CACHE": cache}


def bind(threads):
    """Binds this process, and so every tool and subprocess, to `threads` CPUs where possible."""
    if not hasattr(os, "sched_setaffinity"):
        print(f"warning: no CPU affinity on {sys.platform}; only GOMAXPROCS={threads} limits the tools, "
              "and their subprocesses can use more cores. Publish numbers measured on Linux.", flush=True)
        return None
    allowed = sorted(os.sched_getaffinity(0))
    if len(allowed) < threads:
        die(f"--threads {threads} but only {len(allowed)} CPUs are available")
    cpus = allowed[:threads]
    os.sched_setaffinity(0, cpus)
    return cpus


def measure(cmd, env, cwd):
    with tempfile.TemporaryFile() as out:
        start = time.perf_counter()
        proc = subprocess.Popen(cmd, cwd=cwd, env=env, stdout=out, stderr=subprocess.DEVNULL)
        _, status, usage = os.wait4(proc.pid, 0)
        wall = time.perf_counter() - start
        code = os.waitstatus_to_exitcode(status)
        if code not in (0, 1):
            die(f"{cmd[0]} exited with {code} in {cwd}")
        out.seek(0)
        issues = sum(1 for line in out if ISSUE.match(line))

    rss = usage.ru_maxrss / (1024 * 1024 if sys.platform == "darwin" else 1024)  # bytes on macOS, KiB on Linux
    return {"wall_s": wall, "cpu_s": usage.ru_utime + usage.ru_stime, "rss_mb": rss, "issues": issues}


def machine():
    info = {"os": platform.platform(), "python": platform.python_version(), "cpus": os.cpu_count()}
    try:
        if sys.platform == "darwin":
            info["cpu"] = subprocess.run(["sysctl", "-n", "machdep.cpu.brand_string"], capture_output=True,
                                         text=True).stdout.strip()
        else:
            info["cpu"] = next(l.split(":", 1)[1].strip() for l in open("/proc/cpuinfo") if l.startswith("model name"))
    except (OSError, StopIteration):
        info["cpu"] = platform.processor()
    return info


def summarize(runs):
    table = {}
    for suite in SUITES:
        for corpus in CORPORA:
            for tool in TOOLS:
                for phase in PHASES:
                    key = (suite, corpus, tool, phase)
                    rows = [r for r in runs if (r["suite"], r["corpus"], r["tool"], r["phase"]) == key]
                    if rows:
                        table.setdefault(suite, {}).setdefault(corpus, {}).setdefault(tool, {})[phase] = {
                            m: {"median": statistics.median(r[m] for r in rows),
                                "min": min(r[m] for r in rows), "max": max(r[m] for r in rows)}
                            for m in ("wall_s", "cpu_s", "rss_mb")
                        } | {"issues": rows[0]["issues"]}
    return table


def markdown(table, meta):
    bound = "bound to CPUs " + ",".join(map(str, meta["cpu_affinity"])) if meta["cpu_affinity"] else "not bound"
    lines = [f"Serenity at `{meta['serenity']}`, Revive {REVIVE[1]}, golangci-lint {GOLANGCI[1]}, {GO}, "
             f"{meta['threads']} threads ({bound}), {meta['rounds']} rounds, {meta['machine']['cpu']}.", ""]
    for suite, corpora in table.items():
        lines += [f"## {suite}: {SUITES[suite]}", ""]
        for corpus, tools in corpora.items():
            lines += [f"### {corpus} ({CORPORA[corpus]})", "",
                      "| tool | run | time (s) | CPU (s) | memory (MB) | issues | time vs Serenity |",
                      "|---|---|---|---|---|---|---|"]
            for phase in PHASES:
                base = tools["serenity"][phase]["wall_s"]["median"]
                for tool in TOOLS:
                    s = tools[tool][phase]
                    ratio = s["wall_s"]["median"] / base if base else float("nan")
                    lines.append(f"| {tool} | {phase} | {s['wall_s']['median']:.3f} | {s['cpu_s']['median']:.2f} | "
                                 f"{s['rss_mb']['median']:.0f} | {s['issues']} | {ratio:.1f}x |")
            lines.append("")
    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--rounds", type=int, default=10)
    parser.add_argument("--threads", type=int, default=4, help="GOMAXPROCS for every tool (default 4)")
    parser.add_argument("--workdir", default=os.path.join(HERE, ".work"))
    parser.add_argument("--out", default=HERE, help="where to write results.json and results.md")
    parser.add_argument("--suite", choices=["all", *SUITES], default="all",
                        help="which rules to compare (default all): " + "; ".join(f"{k}: {v}" for k, v in SUITES.items()))
    parser.add_argument("--update-expected", action="store_true",
                        help="record this run's issue counts in bench/expected.json")
    args = parser.parse_args()

    if not hasattr(os, "wait4"):
        die("needs Linux or macOS (os.wait4)")

    work = os.path.abspath(args.workdir)
    env = environment(args.threads, os.path.join(work, "gocache"))
    binaries, corpora = prepare(work, env)
    env = targeting_linux(env)
    cpus = bind(args.threads)
    suites = list(SUITES) if args.suite == "all" else [args.suite]
    commit = subprocess.run(["git", "rev-parse", "--short", "HEAD"], cwd=ROOT, capture_output=True,
                            text=True).stdout.strip() or "unknown"

    runs = []
    for rnd in range(args.rounds + 1):  # round 0 warms the page cache and is discarded
        for suite in suites:
            for corpus in CORPORA:
                order = TOOLS[:]
                random.Random(f"{suite}/{rnd}/{corpus}").shuffle(order)
                for tool in order:
                    with tempfile.TemporaryDirectory(dir=work) as cache:
                        for phase in PHASES:
                            cmd, extra = command(suite, tool, binaries[tool], cache)
                            r = measure(cmd, dict(env, **extra), corpora[corpus])
                            r.update(round=rnd, suite=suite, corpus=corpus, tool=tool, phase=phase)
                            print(f"round {rnd:2} {suite:10} {corpus:6} {tool:14} {phase:6} {r['wall_s']:7.3f}s "
                                  f"cpu {r['cpu_s']:7.2f}s {r['rss_mb']:6.0f}MB {r['issues']:5} issues", flush=True)
                            if rnd > 0:
                                runs.append(r)

    # Every run of a tool on a project must report the same issues, and so must every machine.
    counts = {}
    for r in runs:
        counts.setdefault(r["suite"], {}).setdefault(r["corpus"], {}).setdefault(r["tool"], set()).add(r["issues"])
    unstable = {f"{s}/{c}/{t}": sorted(v) for s, cs in counts.items() for c, tools in cs.items()
                for t, v in tools.items() if len(v) > 1}
    if unstable:
        die(f"issue counts changed between runs: {unstable}")
    counts = {s: {c: {t: v.pop() for t, v in tools.items()} for c, tools in cs.items()} for s, cs in counts.items()}

    expected_path = os.path.join(HERE, "expected.json")
    stored = json.load(open(expected_path)) if os.path.exists(expected_path) else {}
    if args.update_expected:
        with open(expected_path, "w") as f:
            json.dump(stored | counts, f, indent=2)
            f.write("\n")
    else:
        expected = {suite: stored.get(suite) for suite in suites}
        if counts != expected:
            die("not the same benchmark: the issue counts differ from bench/expected.json, so the tools, "
                f"the projects or Serenity's rules are not the published ones.\n got: {counts}\nwant: {expected}")

    meta = {"serenity": commit, "go": GO, "revive": REVIVE[1], "golangci-lint": GOLANGCI[1],
            "threads": args.threads, "cpu_affinity": cpus, "rounds": args.rounds, "suites": suites,
            "corpora": CORPORA, "machine": machine(),
            "date": time.strftime("%Y-%m-%d")}
    table = summarize(runs)
    os.makedirs(args.out, exist_ok=True)
    with open(os.path.join(args.out, "results.json"), "w") as f:
        json.dump({"meta": meta, "summary": table, "runs": runs}, f, indent=1)
    report = markdown(table, meta)
    with open(os.path.join(args.out, "results.md"), "w") as f:
        f.write(report + "\n")
    print("\n" + report)


if __name__ == "__main__":
    main()
