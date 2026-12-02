"""Check the actual plans from every task that publishes Gogios configuration.

Only local plans are rendered. GONF_TEST_BINARY may name an already-built
candidate to avoid rebuilding it; otherwise the current checkout is compiled.
"""
import base64
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
# OpenBSD's /etc/rc empties /var/run at every boot, and the state holds CRITICAL
# changes that have not been mailed yet. So it must not be there (task vr4).
STATE_DIR = "/var/db/gogios"
OLD_STARTUP_LINES = (
    "if [ ! -d /var/run/gogios ]; then mkdir /var/run/gogios; fi",
    "chown _gogios /var/run/gogios")


class GogiosPlanTests(unittest.TestCase):
    def check_persistent_state(self, operations, startup_lines):
        """The state directory is private, and both hosts drop the old lines."""
        directories = [op for op in operations if op.get("path") == STATE_DIR]
        self.assertEqual(
            [(op["mode"], op["owner"], op["group"]) for op in directories],
            [("0700", "_gogios", "_gogios")] * 2)
        removed = [line for op in operations if op.get("path") == "/etc/rc.local"
                   for line in op.get("remove_lines", [])]
        for line in OLD_STARTUP_LINES:
            self.assertEqual(startup_lines.count(line), 0)
            self.assertEqual(removed.count(line), 2)
        leftovers = [op for op in operations if "/var/run/gogios" in json.dumps(
            {key: value for key, value in op.items() if key != "remove_lines"})]
        self.assertEqual(leftovers, [])

    def check_status_file_checks(self, operations, config):
        """Status checks (task pr4): Immediate, never muted or delayed, and
        the plugin is installed before the configuration that names it."""
        plugin = "/usr/local/bin/check_status_file"
        names = sorted(name for name in config["Checks"] if name.startswith("Check Status "))
        self.assertEqual(names, ["Check Status Alerts pi2", "Check Status Alerts pi3",
                                 "Check Status Health pi2", "Check Status Health pi3"])
        for name in names:
            check = config["Checks"][name]
            self.assertEqual(check["Plugin"], plugin)
            self.assertIs(check.get("Immediate"), True)
            for absent in ("OnlyIfNotExists", "DependsOn", "RunInterval", "Local"):
                self.assertNotIn(absent, check, name)
        paths = [op.get("path") for op in operations]
        installs = [i for i, path in enumerate(paths) if path == plugin]
        configs = [i for i, path in enumerate(paths) if path == "/etc/gogios.json"]
        self.assertEqual(len(installs), 2)
        self.assertEqual([op["mode"] for op in operations if op.get("path") == plugin],
                         ["0755", "0755"])
        for install, conf in zip(installs, configs):
            self.assertLess(install, conf)

    def test_all_writers_preserve_private_mode_and_identical_configuration(self):
        binary = os.environ.get("GONF_TEST_BINARY")
        command = [binary] if binary else ["go", "run", "./cmd/gonf"]
        environment = dict(os.environ, GONF_CONF_ROOT=str(ROOT))
        baseline = None
        for task in ("frontends_low_risk", "frontends_gogios",
                     "frontends_d_tail_checks"):
            with self.subTest(task=task), tempfile.TemporaryDirectory() as directory:
                result = subprocess.run(
                    command + ["plan", "-o", directory, task],
                    cwd=ROOT / "gonf", env=environment, capture_output=True,
                    text=True, timeout=60)
                self.assertEqual(result.returncode, 0, result.stderr)
                operations = [json.loads(line) for line in
                              (Path(directory) / "plan.jsonl").read_text().splitlines()]
                if task == "frontends_gogios":
                    startup_lines = [line for op in operations
                                     if op.get("path") == "/etc/rc.local"
                                     for line in op.get("add_lines", [])]
                    self.assertEqual(startup_lines.count(
                        "rm -f /var/db/f3s/monitoring/f3s_taken_down"), 2)
                    self.check_persistent_state(operations, startup_lines)
                    gogios_operations = operations
                configs = [op for op in operations
                           if op.get("path") == "/etc/gogios.json"]
                self.assertEqual(len(configs), 2)
                contents = []
                for config in configs:
                    self.assertEqual(
                        (config["mode"], config["owner"], config["group"]),
                        ("0640", "root", "_gogios"))
                    contents.append(json.loads(base64.b64decode(config["content_b64"])))
                    self.assertEqual(contents[-1]["StateDir"], STATE_DIR)
                if baseline is None:
                    baseline = contents
                self.assertEqual(contents, baseline)
        self.check_status_file_checks(gogios_operations, baseline[0])


if __name__ == "__main__":
    unittest.main()
