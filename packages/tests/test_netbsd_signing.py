#!/usr/bin/env python3
"""Tests of scripts/sign-netbsd-package.py with throwaway keys; needs openssl.

test_netbsd_client.sh checks the result against the real NetBSD pkg_add.
"""
import io
import os
import pathlib
import subprocess
import tarfile
import tempfile
import unittest

SIGNER = pathlib.Path(__file__).resolve().parent.parent / "scripts" / "sign-netbsd-package.py"
BIN = "usr/local/bin/tool"
LINK = "usr/local/libexec/cgi-bin/tool"
PLIST = ["@name tool-1.0", "@cwd /", "@owner root", "@group wheel", BIN, "@comment MD5:0", LINK,
         "@comment Symlink:../../bin/tool", "@cwd /", "@ignore", "+COMMENT", "@ignore", "+DESC",
         "@ignore", "+BUILD_INFO"]


class SignerTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.keys = tempfile.TemporaryDirectory()
        for name in ("good", "other"):
            subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "2",
                            "-keyout", f"{cls.keys.name}/{name}.key", "-out", f"{cls.keys.name}/{name}.pem",
                            "-subj", f"/CN={name}", "-addext", "keyUsage=critical,digitalSignature",
                            "-addext", "extendedKeyUsage=codeSigning,emailProtection"],
                           check=True, capture_output=True)

    @classmethod
    def tearDownClass(cls):
        cls.keys.cleanup()

    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.dir = pathlib.Path(directory.name)
        (self.dir / "tool").write_bytes(b"built here" * 10000)

    def package(self, plist=None, binary=None, extra=(), mode=0o755, target="../../bin/tool", name="tool-1.0"):
        path = self.dir / f"{name}.tgz"
        members = [("+CONTENTS", "\n".join(plist or PLIST).encode() + b"\n", 0o644), ("+COMMENT", b"c", 0o444),
                   ("+DESC", b"d", 0o444), ("+BUILD_INFO", b"b", 0o644),
                   (BIN, binary or (self.dir / "tool").read_bytes(), mode), *extra]
        with tarfile.open(path, "w:gz") as archive:
            for member, data, member_mode in members:
                info = tarfile.TarInfo(member)
                info.size, info.mode = len(data), member_mode
                archive.addfile(info, io.BytesIO(data))
            link = tarfile.TarInfo(LINK)
            link.type, link.linkname = tarfile.SYMTYPE, target
            archive.addfile(link)
        return path

    def sign(self, package, cert="good", expect=True):
        self.signed = self.dir / "signed.tgz"
        arguments = [SIGNER, "--key", f"{self.keys.name}/good.key", "--cert", f"{self.keys.name}/{cert}.pem",
                     "--link", f"{LINK}=../../bin/tool"]
        if expect:
            arguments += ["--expect", f"{BIN}={self.dir}/tool"]
        return subprocess.run([*arguments, package, self.signed], capture_output=True, text=True, check=False)

    def assert_refused(self, result, reason):
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(reason, result.stderr)
        self.assertFalse(self.signed.exists())

    def test_signs_and_keeps_the_package_unchanged(self):
        package = self.package()
        result = self.sign(package)
        self.assertEqual(result.returncode, 0, result.stderr)
        signed = self.signed.read_bytes()
        self.assertTrue(signed.startswith(b"!<arch>\n+PKG_HASH "))
        self.assertIn(package.read_bytes(), signed)

    def test_refuses_changed_or_additional_content(self):
        cases = {
            "changed binary": ({"binary": b"evil"}, "differs from"),
            "extra file": ({"extra": [("etc/rc.d/evil", b"x", 0o755)]}, "unexpected etc/rc.d/evil"),
            "install script": ({"extra": [("+INSTALL", b"x", 0o755)]}, "unexpected +INSTALL"),
            "duplicate file": ({"extra": [(BIN, b"evil", 0o755)]}, "appears twice"),
            "setuid": ({"mode": 0o4755}, "has mode"),
            "link elsewhere": ({"target": "/tmp/evil"}, "unexpected " + LINK),
            "command": ({"plist": PLIST + ["@exec id"]}, "unexpected '@exec id'"),
            "other prefix": ({"plist": PLIST + ["@cwd /tmp"]}, "unexpected '@cwd /tmp'"),
            "listed only": ({"plist": PLIST + ["etc/passwd"]}, "packing list differs"),
            "other name": ({"name": "tool-2.0"}, "contains tool-1.0"),
        }
        for case, (changes, reason) in cases.items():
            with self.subTest(case):
                self.assert_refused(self.sign(self.package(**changes)), reason)

    def test_refuses_unlisted_file_and_wrong_certificate(self):
        self.assert_refused(self.sign(self.package(), expect=False), "unexpected " + BIN)
        self.assert_refused(self.sign(self.package(), cert="other"), "openssl")

    def test_refuses_open_key_and_existing_output(self):
        key = f"{self.keys.name}/good.key"
        os.chmod(key, 0o640)
        self.addCleanup(os.chmod, key, 0o600)
        self.assert_refused(self.sign(self.package()), "readable by others")
        os.chmod(key, 0o600)
        (self.dir / "signed.tgz").write_text("keep")
        self.assertNotEqual(self.sign(self.package()).returncode, 0)
        self.assertEqual(self.signed.read_text(), "keep")


if __name__ == "__main__":
    unittest.main()
