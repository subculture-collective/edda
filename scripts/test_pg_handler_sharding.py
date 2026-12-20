import hashlib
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

from select_pg_handler_shard import PACKAGE, compiled_universe, partition


ROOT = Path(__file__).resolve().parents[1]
TERMINAL = f"ok\t{PACKAGE}\t0.005s"
MEASURED = ROOT / "scripts" / "pg_handler_shards.json"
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

    def test_measured_exact_and_new_cases_assigned_once(self):
        manifest = json.loads(MEASURED.read_text())
        flat = set().union(*manifest)
        expected = [
            (529, "bb98940a1d331ebcf72eb2f487ad265bf48a09d06c3e30df5ac2f62455ede928"),
            (499, "5ff2d06e04ceb63a1e5d2da67d039c5935a2077c7c22b39da3ce2c5b25a63436"),
        ]
        for cases, (count, checksum) in zip(partition(manifest, flat), expected, strict=True):
            self.assertEqual(len(cases), count)
            self.assertEqual(hashlib.sha256(("\n".join(sorted(cases))+"\n").encode()).hexdigest(), checksum)
        new = flat | {"TestIntegrationNew", "TestAlsoIntegrationNew"}
        a, b = partition(manifest, new)
        self.assertFalse(a & b)
        self.assertEqual(a | b, new)
        self.assertEqual(partition(manifest, set(reversed(sorted(new)))), [a, b])

    def test_malformed_duplicate_or_stale_partition_fails_closed(self):
        first, second = "TestIntegrationFirst", "TestIntegrationSecond"
        for groups in (None, [], [[first], [first]], [[first, first], [second]],
                       [[first], [second + ".*"]], [[first], ["TestIntegrationStale"]],
                       [["TestShortcut"], [second]], [[], []]):
            with self.subTest(groups=groups), self.assertRaises(ValueError):
                partition(groups, {first, second})

    def test_selector_is_anchored_and_cli_rejects_failed_discovery(self):
        group = json.loads(MEASURED.read_text())
        cases = sorted(set().union(*group, {"TestIntegrationAnotherCase"}))
        script = ROOT / "scripts" / "select_pg_handler_shard.py"
        result = []
        for arg in ("1", "2"):
            r = subprocess.run([sys.executable, script, arg], text=True, capture_output=True,
                               input="\n".join([*cases, TERMINAL]), check=True)
            self.assertTrue(r.stdout.startswith("^("))
            self.assertTrue(r.stdout.rstrip().endswith(")$"))
            pattern = re.compile(r.stdout.strip())
            self.assertFalse(pattern.search("prefix" + group[int(arg)-1][0]))
            self.assertFalse(pattern.search(group[int(arg)-1][0] + "_unexpected"))
            result.append({case for case in cases if pattern.fullmatch(case)})
        self.assertFalse(result[0] & result[1])
        self.assertEqual(result[0] | result[1], set(cases))
        r = subprocess.run([sys.executable, script, "1"], text=True, capture_output=True,
                           input="TestIntegrationAnotherCase\n")
        self.assertNotEqual(r.returncode, 0)
        self.assertEqual(r.stdout, "")


class ShellRunnerTests(unittest.TestCase):
    def test_native_selection_status_and_signal_are_not_hidden(self):
        script = ROOT / "scripts" / "run_pg_handler_shard.sh"
        driver = '''#!/usr/bin/env python3
import json, os, signal, sys
from pathlib import Path
args = sys.argv[1:]
with open(os.environ['CALLS'], 'a') as f:
    f.write(json.dumps(args) + '\\n')
if '-list' in args:
    if os.environ.get('LIST_FAILED'):
        sys.exit(2)
    measured = json.loads(Path('scripts/pg_handler_shards.json').read_text())
    print('\\n'.join(sorted(set().union(*measured))))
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
                r = subprocess.run(["bash", script, "1"], cwd=ROOT, env={**env, **change},
                                   capture_output=True)
                self.assertEqual(r.returncode, expected)
                argv = [json.loads(line) for line in calls.read_text().splitlines()]
                self.assertEqual(len(argv), call_count)
                self.assertEqual(argv[0], ["test", "-tags", "integration", "-list",
                                           "Integration", "-count=1", "-timeout", "10m", "./internal/handlers"])
                if len(argv) == 2:
                    self.assertEqual(argv[1][:5], ["test", "-tags", "integration", "-run", argv[1][4]])
                    self.assertEqual(argv[1][5:], ["-count=1", "-timeout", "10m", "./internal/handlers"])
                    self.assertTrue(argv[1][4].startswith("^("))
                    self.assertTrue(argv[1][4].endswith(")$"))
                self.assertEqual({p.name for p in path.iterdir()}, {"go", "calls"})


class MirrorGateTests(unittest.TestCase):
    @staticmethod
    def results(go):
        selected = "success" if go == "true" else "skipped"
        return {"changes": {"result": "success", "outputs": {"go": go}},
                "test": {"result": selected}, "integration": {"result": selected},
                "integration-shard-two": {"result": selected},
                "frontend": {"result": "success"}, "frontend-behavior": {"result": "skipped"}}

    def evaluate(self, results):
        return subprocess.run([sys.executable, "-O", "-c", GATE], capture_output=True,
                              env={**os.environ, "RESULTS": json.dumps(results)}).returncode

    def test_both_go_shards_must_succeed_or_legitimately_skip(self):
        for go in ("true", "false"):
            self.assertEqual(self.evaluate(self.results(go)), 0)
            wanted = self.results(go)["integration"]["result"]
            for job in ("test", "integration", "integration-shard-two"):
                for state in ("success", "skipped", "failure", "cancelled"):
                    if state == wanted:
                        continue
                    with self.subTest(go=go, job=job, state=state):
                        results = self.results(go)
                        results[job]["result"] = state
                        self.assertNotEqual(self.evaluate(results), 0)

    def test_missing_changed_area_or_existing_required_result_fails_closed(self):
        for absence in ("integration", "integration-shard-two", "changes"):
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
