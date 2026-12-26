import json
import os
from pathlib import Path
import re
import signal
import subprocess
import sys
import tempfile
import textwrap
import unittest

from select_pg_handler_shard import PACKAGE, SLOW, compiled_universe, partition


ROOT = Path(__file__).resolve().parents[1]
TERMINAL = f"ok\t{PACKAGE}\t0.005s"
CASES = {f"TestIntegrationCase{i}" for i in range(400)}
GATE = textwrap.dedent((ROOT / ".github" / "workflows" / "mirror-ci.yml")
                       .read_text().rsplit("python3 - <<'PY'\n", 1)[1].rsplit("          PY", 1)[0])


class PartitionTests(unittest.TestCase):
    def test_original_unanchored_test_selection_excludes_benchmarks(self):
        cases = compiled_universe(["TestIntegrationEarly", "TestLateIntegration",
                                   "ExampleIntegration", "FuzzIntegration",
                                   "BenchmarkIntegration", TERMINAL])
        self.assertEqual(cases, {"TestIntegrationEarly", "TestLateIntegration",
                                 "ExampleIntegration", "FuzzIntegration"})

    def test_missing_failed_or_invalid_discovery_does_not_pass(self):
        for listing in (
            ["TestIntegrationEarly"],
            [TERMINAL],
            ["TestWrongName", TERMINAL],
            ["TestIntegrationEarly", "TestIntegrationEarly", TERMINAL],
            ["TestIntegrationEarly", TERMINAL, "TestIntegrationLate"],
            ["TestIntegrationEarly", "diagnostic", TERMINAL],
        ):
            with self.subTest(listing=listing), self.assertRaises(ValueError):
                compiled_universe(listing)

    def test_every_case_is_in_one_shard_of_similar_size(self):
        for total in (1, 2, 4):
            shards = partition(CASES, total)
            self.assertEqual(sum(map(len, shards)), len(CASES))
            self.assertEqual(set().union(*shards), CASES)
            self.assertLess(max(map(len, shards)), 1.3 * len(CASES) / total)
            self.assertEqual(partition(set(reversed(sorted(CASES))), total), shards)

    def test_a_new_case_moves_no_other(self):
        before, after = partition(CASES, 4), partition(CASES | {"TestIntegrationNew"}, 4)
        self.assertEqual([a - {"TestIntegrationNew"} for a in after], before)

    def test_slow_cases_are_dealt_out_and_still_exist(self):
        source = "".join(p.read_text() for p in (ROOT / "internal" / "handlers").glob("*_integration_test.go"))
        for name in SLOW:
            self.assertIn(f"func {name}(", source)
        shards = partition(CASES | set(SLOW), 16)
        self.assertEqual(set().union(*shards), CASES | set(SLOW))
        self.assertEqual(sum(map(len, shards)), len(CASES) + len(SLOW))
        slow = [len(shard & set(SLOW)) for shard in shards]
        self.assertLessEqual(max(slow) - min(slow), 1)
        # The shard with the slowest case gets fewer of the others.
        self.assertLess(len(shards[0]), len(shards[-1]))

    def test_an_empty_shard_fails(self):
        with self.assertRaises(ValueError):
            partition({"TestIntegrationOnly"}, 2)

    def test_selector_is_anchored_and_cli_rejects_bad_input(self):
        script = ROOT / "scripts" / "select_pg_handler_shard.py"

        def run(*args, listing=(*sorted(CASES), TERMINAL)):
            return subprocess.run([sys.executable, script, *args], text=True, capture_output=True,
                                  input="\n".join(listing))
        result = []
        for arg in "1234":
            r = run(arg, "4")
            self.assertEqual(r.returncode, 0)
            self.assertTrue(r.stdout.startswith("^("))
            self.assertTrue(r.stdout.rstrip().endswith(")$"))
            pattern = re.compile(r.stdout.strip())
            chosen = {case for case in CASES if pattern.fullmatch(case)}
            one = min(chosen)
            self.assertFalse(pattern.search("prefix" + one))
            self.assertFalse(pattern.search(one + "_unexpected"))
            result.append(chosen)
        self.assertEqual(sum(map(len, result)), len(CASES))
        self.assertEqual(set().union(*result), CASES)
        for bad in (run("1", "4", listing=["TestIntegrationAnotherCase"]), run("0", "4"), run("5", "4")):
            self.assertNotEqual(bad.returncode, 0)
            self.assertEqual(bad.stdout, "")


class ShellRunnerTests(unittest.TestCase):
    def test_native_selection_status_and_signal_are_not_hidden(self):
        script = ROOT / "scripts" / "run_pg_handler_shard.sh"
        driver = '''#!/usr/bin/env python3
import json, os, signal, sys
args = sys.argv[1:]
with open(os.environ['CALLS'], 'a') as f:
    f.write(json.dumps(args) + '\\n')
if '-list' in args:
    if os.environ.get('LIST_FAILED'):
        sys.exit(2)
    print('\\n'.join(f'TestIntegrationCase{i}' for i in range(40)))
    print(os.environ['PACKAGE_STATUS'])
elif os.environ.get('SIGNAL'):
    os.kill(os.getpid(), signal.SIGTERM)
else:
    sys.exit(int(os.environ.get('GO_STATUS', '0')))
'''
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)
            command = path / "go"
            command.write_text(driver)
            command.chmod(0o700)
            calls = path / "calls"
            env = {**os.environ, "PATH": f"{path}:{os.environ['PATH']}",
                   "CALLS": str(calls), "PACKAGE_STATUS": TERMINAL, "TMPDIR": str(path)}
            for change, expected, call_count in (
                ({}, 0, 2), ({"GO_STATUS": "7"}, 7, 2),
                ({"SIGNAL": "yes"}, -signal.SIGTERM, 2), ({"LIST_FAILED": "yes"}, 2, 1),
            ):
                calls.write_text("")
                r = subprocess.run(["bash", script, "1", "4"], cwd=ROOT, env={**env, **change},
                                   capture_output=True)
                self.assertEqual(r.returncode, expected)
                argv = [json.loads(line) for line in calls.read_text().splitlines()]
                self.assertEqual(len(argv), call_count)
                self.assertEqual(argv[0], ["test", "-tags", "integration", "-list",
                                           "Integration", "-count=1", "-timeout", "10m", "./internal/handlers"])
                if len(argv) == 2:
                    self.assertEqual(argv[1][:5], ["test", "-tags", "integration", "-run", argv[1][4]])
                    self.assertEqual(argv[1][5:], ["-count=1", "-timeout", "15m", "./internal/handlers"])
                    self.assertTrue(argv[1][4].startswith("^("))
                    self.assertTrue(argv[1][4].endswith(")$"))
                self.assertEqual({p.name for p in path.iterdir()}, {"go", "calls"})


class MirrorGateTests(unittest.TestCase):
    @staticmethod
    def results(go):
        selected = "success" if go == "true" else "skipped"
        return {"changes": {"result": "success", "outputs": {"go": go}},
                "test": {"result": selected}, "integration": {"result": selected},
                "integration-handlers": {"result": selected},
                "frontend": {"result": "success"}, "frontend-behavior": {"result": "skipped"}}

    def evaluate(self, results):
        return subprocess.run([sys.executable, "-O", "-c", GATE], capture_output=True,
                              env={**os.environ, "RESULTS": json.dumps(results)}).returncode

    def test_the_go_jobs_must_succeed_or_legitimately_skip(self):
        for go in ("true", "false"):
            self.assertEqual(self.evaluate(self.results(go)), 0)
            wanted = self.results(go)["integration"]["result"]
            for job in ("test", "integration", "integration-handlers"):
                for state in ("success", "skipped", "failure", "cancelled"):
                    if state == wanted:
                        continue
                    with self.subTest(go=go, job=job, state=state):
                        results = self.results(go)
                        results[job]["result"] = state
                        self.assertNotEqual(self.evaluate(results), 0)

    def test_missing_changed_area_or_existing_required_result_fails_closed(self):
        for absence in ("integration", "integration-handlers", "changes"):
            results = self.results("true")
            del results[absence]
            self.assertNotEqual(self.evaluate(results), 0)
        for false_output in (None, "", "True", True):
            results = self.results("true")
            results["changes"]["outputs"]["go"] = false_output
            self.assertNotEqual(self.evaluate(results), 0)
        for job in ("changes", "test", "frontend", "frontend-behavior"):
            results = self.results("true")
            results[job]["result"] = "failure"
            self.assertNotEqual(self.evaluate(results), 0)


if __name__ == "__main__":
    unittest.main()
