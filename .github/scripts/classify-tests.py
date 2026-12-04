#!/usr/bin/env python3
"""classify-tests.py TEST.json SUMMARY.md

Reads the output of `go test -json ./...` and sorts its failures: those of
sudoku (v1 or v2) fail the release, the others are upstream's and are only
listed. A failure is sudoku's when its package path or its test name
mentions sudoku, or when a package with sudoku tests fails as a whole (it
did not build, or it panicked), since its sudoku tests then did not run.

Writes a Markdown summary, with the output of each sudoku failure, and
exits 1 if any sudoku test failed.
"""

import json
import os
import re
import sys
from collections import defaultdict

SUDOKU = re.compile(r"sudoku", re.I)
SUDOKU_TEST = re.compile(r"^func (Test|Benchmark)\w*sudoku", re.I | re.M)
TAIL = 80  # lines of output kept per failure


def sudoku_packages(module="github.com/metacubex/mihomo"):
    """Packages with sudoku tests, from the sources: one that fails to
    build sends no test events."""
    pkgs = set()
    for d, _, files in os.walk("."):
        if "/." in d:
            continue
        for name in files:
            if name.endswith("_test.go"):
                with open(os.path.join(d, name), encoding="utf-8", errors="replace") as f:
                    if SUDOKU_TEST.search(f.read()):
                        pkgs.add(module + d[1:])
                        break
    return pkgs


def main(path, summary):
    output = defaultdict(list)  # (package, test) -> lines
    failed = []  # (package, test), test "" for the package itself
    passed_tests = defaultdict(int)
    sudoku_pkgs = sudoku_packages()
    with open(path, encoding="utf-8", errors="replace") as f:
        for line in f:
            try:
                ev = json.loads(line)
            except ValueError:
                continue  # build errors print plain text before the events
            pkg, test, action = ev.get("Package", ""), ev.get("Test", ""), ev.get("Action")
            if test and SUDOKU.search(test):
                sudoku_pkgs.add(pkg)
            if action == "output":
                output[(pkg, test)].append(ev.get("Output", ""))
            elif action == "fail":
                failed.append((pkg, test))
            elif action == "pass" and test:
                passed_tests[pkg] += 1

    failed_tests = {p for p, t in failed if t}
    fatal, ignored = [], []
    for pkg, test in failed:
        if test and "/" in test and (pkg, test.split("/")[0]) in failed:
            continue  # its parent is reported
        panicked = any("panic: " in l for (p, _), ls in output.items() if p == pkg for l in ls)
        if not test and pkg in failed_tests and not (panicked and pkg in sudoku_pkgs):
            continue  # the package fails for its tests, reported one by one
        whole = not test  # the package failed as a whole: build failure or panic
        if SUDOKU.search(pkg) or SUDOKU.search(test) or (whole and pkg in sudoku_pkgs):
            fatal.append((pkg, test))
        else:
            ignored.append((pkg, test))

    with open(summary, "w", encoding="utf-8") as out:
        out.write("## Tests\n\n")
        out.write(f"- sudoku failures: **{len(fatal)}**\n")
        out.write(f"- other failures, ignored: {len(ignored)}\n\n")
        for pkg, test in fatal:
            name = f"{pkg} {test}".strip()
            lines = "".join(output[(pkg, test)]).splitlines()
            out.write(f"### ❌ {name}\n\n```\n")
            out.write("\n".join(lines[-TAIL:]))
            out.write("\n```\n\n")
        if ignored:
            out.write("<details><summary>Ignored failures (not sudoku)</summary>\n\n")
            for pkg, test in ignored:
                out.write(f"- `{pkg}` {test or '(package)'}\n")
            out.write("\n</details>\n")
    return 1 if fatal else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1], sys.argv[2]))
