#!/usr/bin/env python3
"""Choose an exact PostgreSQL handlers -run expression from the compiled list."""

import argparse
import hashlib
import json
import re
import sys
from pathlib import Path

PACKAGE = "git.subcult.tv/subculture-collective/edda/internal/handlers"
CASE = re.compile(r"(?:Test|Fuzz|Example)[A-Za-z0-9_]*")
BENCHMARK = re.compile(r"Benchmark[A-Za-z0-9_]*")
STATUS = re.compile(r"ok\s+" + re.escape(PACKAGE) + r"\s+\d+(?:\.\d+)?s")


def selected(name):
    return isinstance(name, str) and CASE.fullmatch(name) and "Integration" in name


def compiled_universe(lines):
    names = set()
    done = False
    for raw in lines:
        line = raw.strip()
        if not line:
            continue
        if done:
            raise ValueError("unexpected output after compiled handler package status")
        if STATUS.fullmatch(line):
            done = True
            continue
        if BENCHMARK.fullmatch(line) and "Integration" in line:
            continue  # -list includes benchmarks; -run without -bench does not.
        if not selected(line):
            raise ValueError("unexpected compiled handler test-list output")
        if line in names:
            raise ValueError("duplicate name in compiled handler test list")
        names.add(line)
    if not done or not names:
        raise ValueError("missing compiled handler package status or tests")
    return names


def partition(groups, universe):
    if not isinstance(groups, list) or len(groups) != 2:
        raise ValueError("expected exactly two measured handler shards")
    assigned = set()
    result = []
    for group in groups:
        if not isinstance(group, list) or not group:
            raise ValueError("handler shard must be a nonempty measured list")
        cases = set()
        for name in group:
            if not selected(name) or name in assigned:
                raise ValueError("malformed or duplicate measured handler case")
            if name not in universe:
                raise ValueError(f"stale measured handler case: {name}")
            assigned.add(name)
            cases.add(name)
        result.append(cases)
    for name in sorted(universe - assigned):
        index = hashlib.sha256(name.encode("ascii")).digest()[0] % 2
        result[index].add(name)
    if not all(result) or result[0] & result[1] or result[0] | result[1] != universe:
        raise ValueError("handler shards must be nonempty, disjoint and complete")
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("shard", type=int, choices=(1, 2))
    args = parser.parse_args()
    try:
        data = Path(__file__).with_name("pg_handler_shards.json").read_text()
        tests = partition(json.loads(data), compiled_universe(sys.stdin))[args.shard - 1]
    except (OSError, ValueError) as err:
        parser.exit(1, f"handler shard selection: {err}\n")
    print("^(" + "|".join(sorted(tests)) + ")$")


if __name__ == "__main__":
    main()
