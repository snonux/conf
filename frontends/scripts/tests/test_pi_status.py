#!/usr/bin/env python3
"""Offline tests for gonf/rocky/assets/pi-status, the Pi status file writer.

Run: python3 frontends/scripts/tests/test_pi_status.py
dig is replaced by a stub and chronyd by a stand-in on a loopback UDP port;
no other host or network is used.
"""
import http.server
import json
import os
import pathlib
import stat
import subprocess
import sys
import shutil
import socket
import struct
import tempfile
import threading
import time
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parents[3] / "gonf/rocky/assets/pi-status"
CLEAR = SCRIPT.with_name("pi-status-clear")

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
# The writer must not run chronyc (8t4): this one logs the call and fails.
CHRONYC = """#!/bin/sh
echo "chronyc $*" >> "$STUB_LOG"
exit 1
"""

# Leap status per mode of the chronyd stand-in; other modes answer wrongly.
LEAP = {"ok": 0, "insert": 1, "delete": 2, "unsynced": 3}
TRACKING_LENGTH = 104  # chronyd's tracking reply, and so the request too
# Modes whose full-length reply is otherwise valid but has one wrong header
# field (version, packet type, command, reply code), as
# {mode: (version, packet type, command, reply code)}.
BAD_HEADERS = {"version": (5, 2, 33, 5), "type": (6, 1, 33, 5),
               "command": (6, 2, 34, 5), "code": (6, 2, 33, 1)}
STT_BADPKTVERSION, RPY_NULL = 18, 1


class Chronyd:
    """A stand-in for chronyd's command port. It answers a valid tracking
    request (protocol 6, padded to the reply's size) by mode, and keeps the
    requests it got. It drops any other request, so that a writer sending a
    wrong one fails the tests; chronyd itself drops only short or malformed
    requests and answers the others with an error status ("rejected")."""

    def __init__(self):
        self.sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
        self.sock.bind(("127.0.0.1", 0))
        self.port = self.sock.getsockname()[1]
        self.mode, self.requests = "ok", []
        threading.Thread(target=self.serve, daemon=True).start()

    def serve(self):
        while True:
            try:
                request, peer = self.sock.recvfrom(1024)
            except OSError:
                return
            self.requests.append(request)
            reply = self.reply(request)
            if reply is not None:
                self.sock.sendto(reply, peer)

    def reply(self, request):
        if len(request) != TRACKING_LENGTH or any(request[20:]):
            return None
        version, kind, command, attempt, sequence, pad1, pad2 = struct.unpack_from(
            "!BBxxHHIII", request)
        if (version, kind, command, attempt, pad1, pad2) != (6, 1, 33, 0, 0, 0) \
                or self.mode == "silent":
            return None
        if self.mode == "rejected":
            # What chronyd sends for a request it refuses, e.g. one of
            # another protocol version: a bare 28-byte header, RPY_NULL.
            return struct.pack("!BBxxHHH6xI8x", 6, 2, 33, RPY_NULL,
                               STT_BADPKTVERSION, sequence)
        status = 1 if self.mode == "error" else 0
        if self.mode == "foreign":
            sequence ^= 1
        fields = BAD_HEADERS.get(self.mode, (6, 2, 33, 5))
        # The 28-byte reply header: version, packet type, command, reply
        # code, status, the request's sequence.
        header = struct.pack("!BBxxHHH6xI8x", *fields, status, sequence)
        # Reference id, address, stratum 3, leap status, then the rest zero.
        body = struct.pack("!I20xHH", 0x0A000001, 3, LEAP.get(self.mode, 0))
        reply = header + body + bytes(TRACKING_LENGTH - len(header) - len(body))
        return reply[:60] if self.mode == "short" else reply

    def close(self):
        self.sock.close()


def closed_port():
    """Returns a loopback UDP port that nothing listens on."""
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


class StatusTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.chronyd = Chronyd()

    @classmethod
    def tearDownClass(cls):
        cls.chronyd.close()

    def chronyd_port(self, clock):
        """Sets the stand-in's mode; "down" means nothing answers on the port."""
        self.chronyd.mode = clock
        return closed_port() if clock == "down" else self.chronyd.port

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
        env = dict(os.environ, DIG_UDP=udp, DIG_TCP=tcp,
                   STUB_LOG=str(self.dir / "log"),
                   PATH=f"{self.dir}:{os.environ['PATH']}")
        return subprocess.run(
            [sys.executable, str(SCRIPT), "--out", str(self.file),
             "--host", host, "--server", "192.0.2.10", "--timeout", "1",
             "--chronyd-port", str(self.chronyd_port(clock))],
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
        self.assertEqual(len(calls), 2)  # dig twice, and no chronyc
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

    def test_asks_chronyd_once_for_tracking(self):
        self.chronyd.requests.clear()
        self.assertEqual(self.run_writer().returncode, 0)
        self.assertEqual(len(self.chronyd.requests), 1)
        self.assertEqual(len(self.chronyd.requests[0]), TRACKING_LENGTH)

    def test_pending_leap_second_is_synchronised(self):
        for clock in ("insert", "delete"):
            with self.subTest(clock=clock):
                self.assertEqual(self.run_writer(clock=clock).returncode, 0)

    def test_unsynchronised_clock_keeps_the_old_file(self):
        # Not synchronised, no answer, a refused port, a refused request, an
        # error status, a truncated reply, a reply to another request, and
        # full replies with a wrong version, packet type, command or code.
        for clock in ("unsynced", "silent", "down", "rejected", "error", "short",
                      "foreign", *BAD_HEADERS):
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


SS = """#!/bin/sh
# ss -H -n -l -t|-u: prints the listeners named in SS_TCP / SS_UDP.
case "$*" in *-t*) list=$SS_TCP ;; *) list=$SS_UDP ;; esac
[ "$SS_MODE" = fail ] && exit 1
for l in $list; do echo "LISTEN 0 128 $l 0.0.0.0:*"; done
"""
SYSTEMCTL = """#!/bin/sh
# systemctl is-active UNIT
[ "$UNIT_STATE" = active ] && { echo active; exit 0; }
echo inactive; exit 3
"""


class Receiver(http.server.BaseHTTPRequestHandler):
    """A stand-in for the local receiver: GET answers 405 with its marker."""
    mode = "ok"

    def do_GET(self):
        if Receiver.mode == "hang":
            time.sleep(5)
        code = 405 if Receiver.mode in ("ok", "nomarker") else 500
        self.send_response(code)
        if Receiver.mode != "nomarker":
            self.send_header("X-Aux-Reader", "ok")
        self.send_header("Content-Length", "0")
        self.end_headers()

    def log_message(self, *args):
        pass


class LocalChecksTest(StatusTest):
    """Host-local checks and alerts from an event spool (/etc/pi-status/local.json)."""

    @classmethod
    def setUpClass(cls):
        super().setUpClass()
        cls.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Receiver)
        threading.Thread(target=cls.server.serve_forever, daemon=True).start()

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        super().tearDownClass()

    def setUp(self):
        super().setUp()
        Receiver.mode = "ok"
        for name, text in (("ss", SS), ("systemctl", SYSTEMCTL)):
            path = self.dir / name
            path.write_text(text)
            path.chmod(0o755)
        self.spool = self.dir / "spool"
        self.spool.mkdir()
        self.archive = self.dir / "archive"
        self.local = self.dir / "local.json"
        self.config = {
            "unit": "x.service", "address": "192.0.2.5", "tcp": [7001, 7002], "udp": [7003],
            "receiver": "http://127.0.0.1:%d/r" % self.server.server_address[1],
            "spool": str(self.spool), "archive": str(self.archive),
            "max_events": 5, "selftest_max_age": 3600,
        }
        self.write_local()
        self.event("selftest", age=60, selftest=True)

    def write_local(self):
        self.local.write_text(json.dumps(self.config))

    def event(self, name, age=0, kind=2000, src="198.51.100.7", selftest=False):
        path = self.spool / f"{name}.json"
        path.write_text(json.dumps({"t": int(time.time()) - age, "type": kind,
                                    "src": src, "selftest": selftest}))
        return path

    def run_local(self, unit="active", tcp="192.0.2.5:7001 192.0.2.5:7002",
                  udp="192.0.2.5:7003", ss="ok", local=None):
        env = dict(os.environ, DIG_UDP="ok", DIG_TCP="ok",
                   STUB_LOG=str(self.dir / "log"), UNIT_STATE=unit, SS_TCP=tcp,
                   SS_UDP=udp, SS_MODE=ss, PATH=f"{self.dir}:{os.environ['PATH']}")
        return subprocess.run(
            [sys.executable, str(SCRIPT), "--out", str(self.file), "--host", "pi3",
             "--server", "192.0.2.10", "--timeout", "1",
             "--chronyd-port", str(self.chronyd_port("ok")),
             "--local", str(local or self.local)],
            env=env, capture_output=True, text=True, timeout=30)

    def local_status(self, **kwargs):
        result = self.run_local(**kwargs)
        self.assertEqual(result.returncode, 0, result.stderr)
        return self.status()

    def test_no_local_file_keeps_the_plain_status(self):
        status = self.local_status(local=self.dir / "absent.json")
        self.assertEqual(status["health"], {"dns_udp": True, "dns_tcp": True})
        self.assertEqual(status["alerts"],
                         {"active": False, "count": 0, "last_at": None, "recent": []})

    def test_healthy_with_only_self_tests(self):
        status = self.local_status()
        self.assertEqual(status["health"], {"dns_udp": True, "dns_tcp": True,
                                            "aux_service": True, "aux_sockets": True,
                                            "aux_reader": True})
        self.assertEqual(status["alerts"],
                         {"active": False, "count": 0, "last_at": None, "recent": []})

    def test_service_and_sockets(self):
        self.assertFalse(self.local_status(unit="inactive")["health"]["aux_service"])
        for kwargs in ({"tcp": "192.0.2.5:7001"}, {"udp": ""},
                       {"tcp": "0.0.0.0:7001 192.0.2.5:7002"}, {"tcp": "192.0.2.6:7001 192.0.2.5:7002"},
                       {"ss": "fail"}):
            with self.subTest(**kwargs):
                health = self.local_status(**kwargs)["health"]
                self.assertFalse(health["aux_sockets"])
                self.assertTrue(health["aux_service"])
        extra = self.local_status(tcp="192.0.2.5:7001 192.0.2.5:7002 192.0.2.5:7004")
        self.assertTrue(extra["health"]["aux_sockets"])

    def test_reader_fails_when_the_receiver_does(self):
        for mode in ("down", "nomarker", "hang"):
            with self.subTest(mode=mode):
                Receiver.mode = mode
                self.assertFalse(self.local_status()["health"]["aux_reader"])
        Receiver.mode = "ok"
        self.config["receiver"] = "http://127.0.0.1:9/r"  # nothing listens
        self.write_local()
        self.assertFalse(self.local_status()["health"]["aux_reader"])

    def test_reader_fails_without_a_recent_self_test(self):
        (self.spool / "selftest.json").unlink()
        self.assertFalse(self.local_status()["health"]["aux_reader"])
        # A minute either side of selftest_max_age (3600 s): the reader runs
        # after the event is written, so an age of 3599 s could pass the limit
        # on a loaded machine and flake (task 9t4).
        self.event("selftest", age=3660, selftest=True)
        self.assertFalse(self.local_status()["health"]["aux_reader"])
        self.event("selftest", age=3540, selftest=True)
        self.assertTrue(self.local_status()["health"]["aux_reader"])

    def test_events_raise_alerts_newest_first(self):
        self.event("b", age=30, kind=3001, src="203.0.113.9")
        self.event("a", age=10, kind=2000)
        status = self.local_status()
        alerts = status["alerts"]
        self.assertTrue(alerts["active"])
        self.assertEqual(alerts["count"], 2)
        self.assertEqual([e["id"] for e in alerts["recent"]], ["a.json", "b.json"])
        self.assertEqual(alerts["recent"][1], {"id": "b.json", "at": alerts["recent"][1]["at"],
                                               "type": 3001, "source": "203.0.113.9"})
        self.assertEqual(alerts["last_at"], alerts["recent"][0]["at"])
        self.assertTrue(status["health"]["aux_reader"])

    def test_recent_is_bounded(self):
        self.config["max_events"] = 100
        self.write_local()
        for i in range(30):
            self.event("e%02d" % i, age=100 - i)
        alerts = self.local_status()["alerts"]
        self.assertEqual(alerts["count"], 30)
        self.assertEqual(len(alerts["recent"]), 20)
        self.assertEqual(alerts["recent"][0]["id"], "e29.json")

    def test_corrupt_event_is_an_alert(self):
        (self.spool / "bad.json").write_text("{not json")
        (self.spool / "odd.json").write_text(json.dumps({"t": "x", "type": 1, "src": 2}))
        alerts = self.local_status()["alerts"]
        self.assertTrue(alerts["active"])
        self.assertEqual(alerts["count"], 2)
        self.assertEqual({e["type"] for e in alerts["recent"]}, {0})
        self.assertEqual({e["source"] for e in alerts["recent"]}, {""})

    def test_event_that_vanishes_during_the_run_is_skipped(self):
        # A file archived by pi-status-clear or pruned by the receiver
        # between listdir and open; a dangling link has the same outcome.
        (self.spool / "gone.json").symlink_to(self.dir / "absent")
        self.event("real")
        alerts = self.local_status()["alerts"]
        self.assertEqual([e["id"] for e in alerts["recent"]], ["real.json"])

    def test_temporary_files_are_ignored(self):
        (self.spool / ".tmp-1").write_text("partial")
        self.assertFalse(self.local_status()["alerts"]["active"])

    def test_full_spool_fails_the_reader_and_keeps_the_alert(self):
        for i in range(5):
            self.event("e%d" % i, age=i)
        status = self.local_status()
        self.assertFalse(status["health"]["aux_reader"])
        self.assertTrue(status["alerts"]["active"])

    def test_broken_local_file_or_spool_fails_the_run(self):
        self.file.write_text("old")
        self.local.write_text("{broken")
        result = self.run_local()
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIn("pi-status: cannot read host-local checks", result.stderr)
        self.assertEqual(self.file.read_text(), "old")
        self.write_local()
        shutil.rmtree(self.spool)
        result = self.run_local()
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIn("pi-status: cannot read the event spool", result.stderr)
        self.assertEqual(self.file.read_text(), "old")

    def clear(self):
        return subprocess.run([sys.executable, str(CLEAR), "--local", str(self.local),
                               "--status", str(self.file)],
                              capture_output=True, text=True, timeout=20)

    def test_clear_archives_only_the_shown_events(self):
        self.event("a", age=10)
        self.local_status()
        self.event("late", age=0)  # arrives after the status file was written
        result = self.clear()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(sorted(os.listdir(self.archive)), ["a.json"])
        alerts = self.local_status()["alerts"]
        self.assertTrue(alerts["active"])
        self.assertEqual([e["id"] for e in alerts["recent"]], ["late.json"])
        self.assertEqual(self.clear().returncode, 0)
        self.assertFalse(self.local_status()["alerts"]["active"])
        self.assertTrue((self.spool / "selftest.json").exists())

    def test_clear_refuses_names_outside_the_spool(self):
        self.file.write_text(json.dumps({"alerts": {"recent": [{"id": "../local.json"}]}}))
        result = self.clear()
        self.assertEqual(result.returncode, 1)
        self.assertTrue(self.local.exists())


# LocalChecksTest reuses StatusTest's helpers, not its tests.
for _name in [n for n in vars(StatusTest) if n.startswith("test_")]:
    setattr(LocalChecksTest, _name, None)


if __name__ == "__main__":
    unittest.main()
