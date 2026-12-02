#!/usr/bin/env python3
"""Offline tests for gonf/rocky/assets/pi-status, the Pi status file writer.

Run: python3 frontends/scripts/tests/test_pi_status.py
dig and chronyc are replaced by stubs; no host or network is used.
"""
import json
import os
import pathlib
import stat
import subprocess
import sys
import tempfile
import time
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parents[3] / "gonf/rocky/assets/pi-status"

DIG = """#!/bin/sh
echo "$*" >> "$STUB_LOG"
case "$*" in *+tcp*) mode=$DIG_TCP ;; *) mode=$DIG_UDP ;; esac
case $mode in
ok) echo 10.20.0.138 ;;
wrong) echo 192.0.2.1 ;;
empty) ;;
hang) exec sleep 30 ;;
*) echo ';; connection timed out'; exit 9 ;;
esac
"""
CHRONYC = """#!/bin/sh
case $CLOCK in
ok) echo 'Leap status     : Normal' ;;
unsynced) echo 'Leap status     : Not synchronised' ;;
*) echo '506 Cannot talk to daemon'; exit 1 ;;
esac
"""


class StatusTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = pathlib.Path(tmp.name)
        self.out = self.dir / "www"
        self.out.mkdir()
        self.file = self.out / "status.json"
        for name, text in (("dig", DIG), ("chronyc", CHRONYC)):
            path = self.dir / name
            path.write_text(text)
            path.chmod(0o755)

    def run_writer(self, udp="ok", tcp="ok", clock="ok", host="pi2"):
        env = dict(os.environ, DIG_UDP=udp, DIG_TCP=tcp, CLOCK=clock,
                   STUB_LOG=str(self.dir / "log"),
                   PATH=f"{self.dir}:{os.environ['PATH']}")
        return subprocess.run(
            [sys.executable, str(SCRIPT), "--out", str(self.file),
             "--host", host, "--server", "192.0.2.10", "--timeout", "1"],
            env=env, capture_output=True, text=True, timeout=20)

    def status(self):
        return json.loads(self.file.read_text())

    def assert_fails(self, message, **kwargs):
        """Expects exit 1 with the writer's own message; a missing or crashed
        script also exits non-zero, so the exit code alone proves nothing."""
        result = self.run_writer(**kwargs)
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertEqual(result.stderr.count("\n"), 1, result.stderr)
        self.assertIn(f"pi-status: {message}", result.stderr)

    def test_healthy(self):
        before = int(time.time())
        result = self.run_writer()
        self.assertEqual(result.returncode, 0, result.stderr)
        status = self.status()
        stamp = status.pop("generated_at")
        self.assertIs(type(stamp), int)
        self.assertTrue(before <= stamp <= int(time.time()))
        self.assertEqual(status, {
            "schema": 1, "host": "pi2",
            "health": {"dns_udp": True, "dns_tcp": True},
            "alerts": {"active": False, "count": 0, "last_at": None, "recent": []},
        })

    def test_queries_the_given_server_over_both_protocols(self):
        self.run_writer()
        calls = (self.dir / "log").read_text().splitlines()
        self.assertEqual(len(calls), 2)
        self.assertTrue(all("@192.0.2.10" in call for call in calls), calls)
        self.assertEqual(sum("+tcp" in call.split() for call in calls), 1)
        self.assertEqual(sum("+notcp" in call.split() for call in calls), 1)

    def test_dns_failures_are_reported_separately(self):
        for mode in ("fail", "wrong", "empty", "hang"):
            for udp, tcp in ((mode, "ok"), ("ok", mode)):
                with self.subTest(udp=udp, tcp=tcp):
                    result = self.run_writer(udp=udp, tcp=tcp)
                    self.assertEqual(result.returncode, 0, result.stderr)
                    self.assertEqual(self.status()["health"],
                                     {"dns_udp": udp == "ok", "dns_tcp": tcp == "ok"})

    def test_unsynchronised_clock_keeps_the_old_file(self):
        for clock in ("unsynced", "fail"):
            with self.subTest(clock=clock):
                self.file.write_text("old")
                self.assert_fails("clock is not synchronised", clock=clock)
                self.assertEqual(self.file.read_text(), "old")
                self.assertEqual(os.listdir(self.out), ["status.json"])

    def test_unsynchronised_clock_creates_no_file(self):
        self.assert_fails("clock is not synchronised", clock="unsynced")
        self.assertEqual(os.listdir(self.out), [])

    def test_replaces_the_file_atomically(self):
        self.file.write_text("old")
        inode = self.file.stat().st_ino
        with open(self.file) as reader:
            self.assertEqual(self.run_writer().returncode, 0)
            self.assertEqual(reader.read(), "old")
        self.assertNotEqual(self.file.stat().st_ino, inode)
        self.assertEqual(os.listdir(self.out), ["status.json"])

    def test_file_mode_does_not_depend_on_the_umask(self):
        old = os.umask(0o077)
        try:
            self.run_writer()
        finally:
            os.umask(old)
        self.assertEqual(stat.S_IMODE(self.file.stat().st_mode), 0o644)

    def test_failed_rename_leaves_no_temporary_file(self):
        self.file.mkdir()  # a rename onto a directory fails, for root too
        self.assert_fails("cannot write")
        self.assertEqual(os.listdir(self.out), ["status.json"])

    def test_leftover_of_a_killed_run_is_replaced(self):
        (self.out / ".status.json.tmp").write_text("partial")
        self.assertEqual(self.run_writer().returncode, 0)
        self.assertEqual(os.listdir(self.out), ["status.json"])
        self.assertEqual(self.status()["schema"], 1)


if __name__ == "__main__":
    unittest.main()
