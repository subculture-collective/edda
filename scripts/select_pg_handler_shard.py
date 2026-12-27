#!/usr/bin/env python3
"""Choose an exact PostgreSQL handlers -run expression from the compiled list."""

import argparse
from bisect import bisect_right
import hashlib
from itertools import accumulate
import re
import sys

PACKAGE = "git.subcult.tv/subculture-collective/edda/internal/handlers"
CASE = re.compile(r"(?:Test|Fuzz|Example)[A-Za-z0-9_]*")
BENCHMARK = re.compile(r"Benchmark[A-Za-z0-9_]*")
# Seconds the slowest cases take, slowest first. Each goes to the next shard in
# turn, because their hashes can put several in one shard. Add a case that takes
# over a minute.
SLOW = {
    "TestIntegrationWizardSpellScrollsInAFight": 336,
    "TestIntegrationClassActionsStayWithAnotherClass": 325,
    "TestIntegrationRuledFoeEveryStatBlockStartsAFight": 274,
    "TestIntegrationWizardSpellScrolls": 254,
    "TestIntegrationWarlockSpellScrollsInAFight": 236,
    "TestIntegrationSpellImmunityHoldsThroughTheRound": 227,
    "TestIntegrationSpellImmunityShutsEverySpellInAFight": 148,
    "TestIntegrationWarlockSpellScrolls": 142,
    "TestIntegrationDruidSpellScrollsInAFight": 138,
    "TestIntegrationDruidSpellScrolls": 123,
    "TestIntegrationSorcererSpellScrolls": 111,
    "TestIntegrationLevelsInSeveralClasses": 100,
    "TestIntegrationWishDuplicatesSpellsInAFight": 97,
    "TestIntegrationBardSpellScrolls": 83,
    "TestIntegrationSpellImmunityShutsEverySpell": 66,
    "TestIntegrationClericSpellScrollsInAFight": 61,
    "TestIntegrationStorySpells": 61,
    "TestIntegrationWishDuplicatesSpells": 53,
    "TestIntegrationClericSpellScrolls": 51,
    "TestIntegrationToldSpells": 70,
}
OTHERS = 7300  # Seconds all other cases take together.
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


def partition(universe, total):
    result = [set() for _ in range(total)]
    slow = [0] * total
    for i, name in enumerate(n for n in SLOW if n in universe):
        result[i % total].add(name)
        slow[i % total] += SLOW[name]
    # A shard's share of the other cases is the time its slow ones leave.
    budget = (sum(slow) + OTHERS) / total
    ends = list(accumulate(max(budget - s, budget / 10) for s in slow))
    for name in universe - set(SLOW):
        digest = hashlib.sha256(name.encode("ascii")).digest()
        place = int.from_bytes(digest[:4], "big") / 2**32 * ends[-1]
        result[min(bisect_right(ends, place), total - 1)].add(name)
    if not all(result):
        raise ValueError("a handler shard has no tests")
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("shard", type=int, help="this shard, from 1")
    parser.add_argument("total", type=int, help="how many shards there are")
    args = parser.parse_args()
    if not 1 <= args.shard <= args.total:
        parser.error("shard must be from 1 to total")
    try:
        tests = partition(compiled_universe(sys.stdin), args.total)[args.shard - 1]
    except ValueError as err:
        parser.exit(1, f"handler shard selection: {err}\n")
    print("^(" + "|".join(sorted(tests)) + ")$")


if __name__ == "__main__":
    main()
