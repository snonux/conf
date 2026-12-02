#!/usr/bin/env python3
"""Offline tests for gonf/rocky/assets/wgmesh-in-sync.

Run: python3 frontends/scripts/tests/test_wgmesh_in_sync.py
firewall-cmd and firewall-offline-cmd are stubs that print prepared output.
"""
import os
import pathlib
import subprocess
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parents[3] / "gonf/rocky/assets/wgmesh-in-sync"

ZONE = """wgmesh{active}
  target: DROP
  icmp-block-inversion: no
  interfaces: wg0
  services: 
  ports: 
  protocols: icmp ipv6-icmp
  rich rules: 
{rules}"""
POLICY = """wgmesh-deny{active}
  priority: -100
  target: DROP
  ingress-zones: wgmesh
  egress-zones: ANY
"""
RULES = [f'\trule family="ipv4" source address="192.168.2.{n}" port port="8008" protocol="tcp" accept'
         for n in (110, 111)] + [
        f'\trule family="ipv6" source address="fd42:beef:cafe:2::{n}" port port="8008" protocol="tcp" accept'
        for n in (110, 111)]
STUB = """#!/bin/sh
case "$*" in
*--info-zone=wgmesh*) cat "$STUB_DIR/$KIND.zone" ;;
*--info-policy=wgmesh-deny*) cat "$STUB_DIR/$KIND.policy" ;;
*--get-zone-of-interface=wg0*) echo wgmesh ;;
*) exit 1 ;;
esac
"""


class InSyncTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = pathlib.Path(tmp.name)
        for name, kind in (("firewall-cmd", "live"), ("firewall-offline-cmd", "disk")):
            path = self.dir / name
            path.write_text(STUB.replace("$KIND", kind))
            path.chmod(0o755)

    def check(self, disk_rules, live_rules, live_target="DROP"):
        (self.dir / "disk.zone").write_text(ZONE.format(active="", rules="\n".join(disk_rules)))
        (self.dir / "live.zone").write_text(
            ZONE.format(active=" (active)", rules="\n".join(live_rules)).replace(
                "target: DROP", f"target: {live_target}"))
        (self.dir / "disk.policy").write_text(POLICY.format(active=""))
        (self.dir / "live.policy").write_text(POLICY.format(active=" (active)"))
        env = dict(os.environ, STUB_DIR=str(self.dir), PATH=f"{self.dir}:{os.environ['PATH']}")
        return subprocess.run(["sh", str(SCRIPT)], env=env, capture_output=True, text=True).returncode

    def test_same_rules(self):
        self.assertEqual(self.check(RULES, RULES), 0)

    def test_rules_in_another_order(self):
        # firewalld lists rich rules in no fixed order (seen on pi2, 2026-12-02).
        self.assertEqual(self.check(RULES, list(reversed(RULES))), 0)
        self.assertEqual(self.check(RULES, RULES[2:] + RULES[:2]), 0)

    def test_missing_extra_or_changed_rule(self):
        self.assertEqual(self.check(RULES, RULES[:3]), 1)
        self.assertEqual(self.check(RULES[:3], RULES), 1)
        changed = RULES[:3] + [RULES[3].replace("8008", "8009")]
        self.assertEqual(self.check(RULES, changed), 1)

    def test_duplicate_rule_is_a_difference(self):
        self.assertEqual(self.check(RULES, RULES + RULES[:1]), 1)

    def test_other_target(self):
        self.assertEqual(self.check(RULES, RULES, live_target="ACCEPT"), 1)


if __name__ == "__main__":
    unittest.main()
