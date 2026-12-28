#!/usr/bin/env python3
"""Failures with known causes. Run from the project root:
    python3 bench/run.py [case ...]
Needs ./split (make build) and the split-base image."""

import json, pathlib, subprocess, sys, tempfile, time


def put(path, text):
    return f"RUN mkdir -p $(dirname {path}) && echo '{text}' > {path}"


CFG = "/etc/app/c.ini"
TOOL = "/opt/tool/check"
READ = f'. {CFG}; [ "$port" = 8080 ]'
script = "mkdir -p /opt/tool && printf '#!/bin/sh\\n. /opt/tool/lib.sh\\n' > " + TOOL + " && chmod +x " + TOOL

CASES = {
    "missing-file": ([], [put(CFG, "port=8080")], [], READ, {"copy " + CFG}),
    "wrong-content": ([], [put(CFG, "port=8080")], [put(CFG, "port=9")], READ, {"copy " + CFG}),
    "env-var": ([], ["ENV MODE=ok"], ["ENV MODE=no"], '[ "$MODE" = ok ]', {"setenv MODE"}),
    "program-and-library": (
        [], [f"RUN {script}", put("/opt/tool/lib.sh", ": ok")], [], TOOL,
        {"copy " + TOOL, "copy /opt/tool/lib.sh"},
    ),
    "two-causes": (
        [], [put(CFG, "port=8080"), "ENV MODE=ok"], [put(CFG, "port=9"), "ENV MODE=no"],
        READ + ' && [ "$MODE" = ok ]', {"copy " + CFG, "setenv MODE"},
    ),
    "not-executable": (
        [], [f"RUN {script} && echo ':' > /opt/tool/lib.sh"],
        [f"RUN {script} && echo ':' > /opt/tool/lib.sh && chmod -x {TOOL}"], TOOL,
        {"copy " + TOOL},
    ),
    "missing-empty-dir": ([], ["RUN mkdir -p /var/cache/app"], [], "[ -d /var/cache/app ]", {"copy /var/cache/app"}),
    "extra-file": ([], [], [put("/etc/app/override", "x")], "[ ! -e /etc/app/override ]", {"delete /etc/app/override"}),
    # The files are counted but never opened.
    "file-only-listed": (
        [put("/etc/app/d/a", "x")], [put("/etc/app/d/b", "x")], [],
        '[ "$(ls /etc/app/d | wc -l)" -eq 2 ]', {"copy /etc/app/d/b"},
    ),
    # A random result: the only right answer is to refuse.
    "flaky-command": (
        [], ["ENV A=1"], ["ENV A=2"],
        '[ "$(od -An -N1 -tu1 /dev/urandom | tr -d " ")" -lt 128 ]', None,
    ),
}

# Misses we know about. Anything else that is not correct fails the run.
KNOWN_MISSES = {"file-only-listed"}


def docker_build(tag, lines, test, work):
    d = pathlib.Path(work, tag)
    d.mkdir()
    (d / "test.sh").write_text("#!/bin/sh\n" + test + "\n")
    (d / "test.sh").chmod(0o755)
    body = ["FROM split-base", "COPY test.sh /app/test.sh", *lines]
    (d / "Dockerfile").write_text("\n".join(body) + "\n")
    subprocess.run(["docker", "build", "-q", "-t", tag, str(d)], check=True, capture_output=True)


def run_case(name):
    shared, good, bad, test, expected = CASES[name]
    with tempfile.TemporaryDirectory() as work:
        docker_build("bench-good", shared + good, test, work)
        docker_build("bench-bad", shared + bad, test, work)
        log = pathlib.Path(work, "log.jsonl")
        start = time.time()
        subprocess.run(
            ["./split", "run", "-good", "bench-good", "-bad", "bench-bad", "-log", str(log), "--", "./test.sh"],
            capture_output=True, timeout=600,
        )
        seconds = time.time() - start
        events = [json.loads(x) for x in log.read_text().splitlines()] if log.exists() else []
        by_type = {e["type"]: e for e in events}
        suspects = by_type.get("start", {}).get("suspects", [])
        done = by_type.get("done")
        found = {suspects[i] for i in done["set"]} if done else set()
        if done and done["verdict"] == "PROVEN":
            outcome = "correct" if found == expected else "WRONG"
        elif expected is None and "baseline" in by_type.get("error", {}).get("message", ""):
            outcome = "correct refusal"
        else:
            outcome = "missed"
        note = by_type.get("error", {}).get("message", "")
        return outcome, len(suspects), seconds, sorted(found), note


if __name__ == "__main__":
    print("| case | outcome | suspects | seconds |\n|---|---|---|---|", flush=True)
    regressions = []
    for name in sys.argv[1:] or CASES:
        outcome, n, seconds, found, note = run_case(name)
        print(f"| {name} | {outcome} | {n} | {seconds:.0f} |", flush=True)
        print(f"# {name}: found={found} {note}", file=sys.stderr, flush=True)
        if not (outcome.startswith("correct") or outcome == "missed" and name in KNOWN_MISSES):
            regressions.append(name)
    subprocess.run(["docker", "rmi", "-f", "bench-good", "bench-bad"], capture_output=True)
    sys.exit(f"regressions: {regressions}" if regressions else 0)
