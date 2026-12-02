#!/usr/bin/env python3
"""Offline tests for frontends/scripts/check-status-file.pl, the Gogios plugin
that reads a host's status file (written by gonf/rocky/assets/pi-status).

Run: python3 frontends/scripts/tests/test_check_status_file.py
A local HTTP server on 127.0.0.1 serves each case; no other host is used.
Every case also checks that nothing of the file reaches the output: the
Gogios pages are public.
"""
import http.server
import json
import pathlib
import socket
import subprocess
import threading
import time
import unittest

PLUGIN = pathlib.Path(__file__).resolve().parents[1] / "check-status-file.pl"
HOST = "pi9"
# Planted in every served document; it must never appear in the output.
MARKER = "XMARKERX"
NOW = 2_000_000_000


def document(**override):
    """A valid status document for HOST, generated at NOW, with overrides."""
    doc = {
        "schema": 1,
        "host": HOST,
        "generated_at": NOW,
        "health": {"dns_udp": True, "dns_tcp": True},
        "alerts": {"active": False, "count": 0, "last_at": None, "recent": []},
        MARKER + "_extra": MARKER,
    }
    doc.update(override)
    return json.dumps(doc).encode()


def alerts(active, **override):
    value = {"active": active, "count": 1 if active is True else 0,
             "last_at": NOW - 5 if active is True else None,
             "recent": [{"at": NOW - 5, "type": MARKER, "source": MARKER}]}
    value.update(override)
    return value


# path -> (HTTP status, body, delay in seconds, extra headers)
ROUTES = {}


class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/drip":
            body = document()
            self.send_response(200)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            try:
                for byte in body:
                    self.wfile.write(bytes([byte]))
                    self.wfile.flush()
                    time.sleep(0.5)
            except OSError:
                pass
            return
        status, body, delay, headers = ROUTES[self.path]
        time.sleep(delay)
        self.send_response(status)
        for name, value in headers.items():
            self.send_header(name, value)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


def route(name, body=b"", status=200, delay=0, headers=None):
    ROUTES["/" + name] = (status, body, delay, headers or {})
    return name


class PluginTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        cls.port = cls.server.server_address[1]
        threading.Thread(target=cls.server.serve_forever, daemon=True).start()
        # A port with nothing listening, for "unreachable".
        sock = socket.socket()
        sock.bind(("127.0.0.1", 0))
        cls.closed_port = sock.getsockname()[1]
        sock.close()

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()

    def run_plugin(self, mode, path, now=NOW, host=HOST, port=None, extra=()):
        url = "http://127.0.0.1:%d/%s" % (port or self.port, path)
        args = ["perl", str(PLUGIN), "--url", url, "--host", host,
                "--mode", mode, "--timeout", "1", "--now", str(now), *extra]
        result = subprocess.run(args, capture_output=True, text=True, timeout=15)
        output = result.stdout + result.stderr
        self.assertNotIn(MARKER, output)
        self.assertNotIn(MARKER.lower(), output.lower())
        return result.returncode, result.stdout.strip(), result.stderr

    def expect(self, mode, path, code, line, **kwargs):
        got = self.run_plugin(mode, path, **kwargs)
        self.assertEqual((got[0], got[1]), (code, line), got[2])

    # --- health

    def test_health_ok_and_age(self):
        self.expect("health", route("ok", document()), 0, "OK: ok (age 0s)")
        self.expect("health", "ok", 0, "OK: ok (age 42s)", now=NOW + 42)

    def test_health_unreachable_and_timeout(self):
        self.expect("health", "x", 2, "CRITICAL: unreachable", port=self.closed_port)
        self.expect("health", route("slow", document(), delay=3), 2, "CRITICAL: unreachable")

    def test_health_http_status(self):
        self.expect("health", route("missing", b"no", status=404), 2, "CRITICAL: http")
        self.expect("health", route("error", document(), status=500), 2, "CRITICAL: http")
        moved = route("moved", b"", status=302, headers={"Location": "/ok"})
        route("ok", document())
        self.expect("health", moved, 2, "CRITICAL: http")

    def test_health_invalid_documents(self):
        cases = {
            "empty": b"",
            "big": b'{"x":"' + b"a" * 70000 + b'"}',
            "garbage": MARKER.encode() + b"<html>",
            "array": b"[1,2]",
            "schema2": document(schema=2),
            "schemastr": document(schema="1"),
            "otherhost": document(host="pi8"),
            "hostnum": document(host=9),
            "nogen": document(generated_at=None),
            "genstr": document(generated_at=str(NOW)),
            "genfloat": document(generated_at=NOW + 0.5),
            "genneg": document(generated_at=-5),
            "genbool": document(generated_at=True),
            "healthempty": document(health={}),
            "healthlist": document(health=[True]),
            "healthint": document(health={"dns_udp": 1}),
            "healthstr": document(health={"dns_udp": "true"}),
            "noalerts": document(alerts=None),
            "activestr": document(alerts=alerts("true")),
            "countneg": document(alerts=alerts(False, count=-1)),
            "laststr": document(alerts=alerts(False, last_at="x")),
            "nolast": document(alerts={"active": False, "count": 0, "recent": []}),
            "recentdict": document(alerts=alerts(False, recent={})),
            "deep": b"[" * 200 + b"]" * 200,
        }
        for name, body in cases.items():
            with self.subTest(case=name):
                self.expect("health", route("inv-" + name, body), 2, "CRITICAL: invalid")
        missing = json.loads(document())
        del missing["health"]
        self.expect("health", route("inv-nohealth", json.dumps(missing).encode()),
                    2, "CRITICAL: invalid")

    def test_health_time_bounds(self):
        route("ok", document())
        self.expect("health", "ok", 0, "OK: ok (age 600s)", now=NOW + 600)
        self.expect("health", "ok", 2, "CRITICAL: stale", now=NOW + 601)
        self.expect("health", "ok", 2, "CRITICAL: stale", now=NOW + 4242424)
        self.expect("health", "ok", 0, "OK: ok (age 0s)", now=NOW - 300)
        self.expect("health", "ok", 2, "CRITICAL: future", now=NOW - 301)

    def test_health_failed_item_names_nothing(self):
        body = document(health={"dns_udp": True, MARKER: False})
        self.expect("health", route("failed", body), 2, "CRITICAL: failed (age 0s)")

    def test_health_stale_beats_failed(self):
        body = document(health={"dns_udp": False})
        self.expect("health", route("stalefail", body), 2, "CRITICAL: stale",
                    now=NOW + 700)

    def test_health_ignores_alerts(self):
        self.expect("health", route("active", document(alerts=alerts(True))), 0, "OK: ok (age 0s)")

    # --- alerts

    def test_alerts_quiet_fresh_is_ok(self):
        self.expect("alerts", route("ok", document()), 0, "OK: ok")

    def test_alerts_active_is_critical_even_when_stale_or_failed(self):
        body = document(alerts=alerts(True), health={"dns_udp": False})
        route("active", body)
        self.expect("alerts", "active", 2, "CRITICAL: attention")
        self.expect("alerts", "active", 2, "CRITICAL: attention", now=NOW + 86400)
        self.expect("alerts", "active", 2, "CRITICAL: attention", now=NOW - 3600)

    def test_alerts_active_needs_schema_and_host(self):
        self.expect("alerts", route("otherhost", document(host="pi8", alerts=alerts(True))),
                    3, "UNKNOWN: unknown")
        self.expect("alerts", route("schema2", document(schema=2, alerts=alerts(True))),
                    3, "UNKNOWN: unknown")
        self.expect("alerts", route("activestr", document(alerts=alerts("true"))),
                    3, "UNKNOWN: unknown")

    def test_alerts_time_bounds(self):
        route("ok", document())
        self.expect("alerts", "ok", 0, "OK: ok", now=NOW + 600)
        self.expect("alerts", "ok", 0, "OK: ok", now=NOW - 300)
        self.expect("alerts", "ok", 3, "UNKNOWN: unknown", now=NOW + 601)
        self.expect("alerts", "ok", 3, "UNKNOWN: unknown", now=NOW - 301)

    def test_missing_fields(self):
        for field in ("schema", "host", "generated_at", "health", "alerts"):
            doc = json.loads(document())
            del doc[field]
            name = route("drop-" + field, json.dumps(doc).encode())
            with self.subTest(field=field):
                self.expect("health", name, 2, "CRITICAL: invalid")
                self.expect("alerts", name, 3, "UNKNOWN: unknown")
        for field in ("active", "count", "last_at", "recent"):
            doc = json.loads(document())
            del doc["alerts"][field]
            name = route("drop-alerts-" + field, json.dumps(doc).encode())
            with self.subTest(field="alerts." + field):
                self.expect("health", name, 2, "CRITICAL: invalid")
                self.expect("alerts", name, 3, "UNKNOWN: unknown")

    def test_slow_body_ends_at_the_run_limit(self):
        # Headers at once, then one byte every half second: no single read
        # times out, so the plugin's 8 s run limit has to end it.
        started = time.monotonic()
        self.expect("health", "drip", 2, "CRITICAL: unreachable")
        self.expect("alerts", "drip", 3, "UNKNOWN: unknown")
        self.assertLess(time.monotonic() - started, 2 * 9.5)

    def test_alerts_untrusted_is_unknown(self):
        route("ok", document())
        self.expect("alerts", "ok", 3, "UNKNOWN: unknown", now=NOW + 601)
        self.expect("alerts", "ok", 3, "UNKNOWN: unknown", now=NOW - 301)
        self.expect("alerts", "x", 3, "UNKNOWN: unknown", port=self.closed_port)
        self.expect("alerts", route("missing", b"", status=404), 3, "UNKNOWN: unknown")
        self.expect("alerts", route("garbage", b"<html>" + MARKER.encode()), 3, "UNKNOWN: unknown")
        self.expect("alerts", route("nogen", document(generated_at=None)), 3, "UNKNOWN: unknown")
        self.expect("alerts", route("countneg", document(alerts=alerts(False, count=-1))),
                    3, "UNKNOWN: unknown")

    def test_alerts_quiet_with_failed_health_is_ok(self):
        # Health pages for the failed item; Alerts only reports alerts.
        self.expect("alerts", route("failed", document(health={"dns_udp": False})), 0, "OK: ok")

    # --- internal errors are CRITICAL in both modes

    def test_usage_errors_are_critical(self):
        route("ok", document())
        for mode in ("health", "alerts", "bogus"):
            with self.subTest(mode=mode):
                code, out, _ = self.run_plugin(mode, "ok", extra=("--unknown-option",))
                self.assertEqual((code, out), (2, "CRITICAL: error"))
        code, out, _ = self.run_plugin("bogus", "ok")
        self.assertEqual((code, out), (2, "CRITICAL: error"))


if __name__ == "__main__":
    unittest.main()
