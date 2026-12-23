#!/usr/bin/env python3
"""Run the bake orchestrator with fake image/VM tools and dummy credentials."""

import json
import os
from pathlib import Path
import shutil
import signal
import stat
import subprocess
import tempfile
import unittest


REPO = Path(__file__).resolve().parents[3]
HERE = REPO / "f3s/pi-netbsd/bake"
PASSWORD = "fixturePass1"

# Each fake command runs as a separate process, as in the real orchestrator.
# No image download, QEMU process, HTTP listener or guest is started.
FAKE_TOOL = r'''#!/usr/bin/python3
import json
import os
from pathlib import Path
import signal
import stat
import sys
import time

tool = Path(sys.argv[0]).name
scenario = os.environ["FIXTURE_SCENARIO"]
state = Path(os.environ["FIXTURE_STATE"])
work = Path(os.environ["FIXTURE_WORK"])

if tool == "sha512sum":
    sys.stdin.read()
elif tool == "gunzip":
    sys.stdout.write("fixture image")
elif tool == "gzip":
    if sys.argv[1] == "-c":
        data = json.loads(state.read_text())
        assert not Path(data["seed"]).exists(), "seed outlived provisioning"
        assert state.with_suffix(".stopped").exists(), "server still running"
        sys.stdout.write("fixture golden image")
elif tool == "openssl":
    if scenario == "password-error":
        sys.exit(23)
    print("fixturePass1")
elif tool == "awk":
    # awk also reads the inventory; only the render call gets the password.
    if scenario == "render-error" and "pw=fixturePass1" in sys.argv:
        sys.exit(24)
    os.execv(os.environ["FIXTURE_AWK"], ["awk", *sys.argv[1:]])
elif tool == "python3":
    seed = Path(sys.argv[sys.argv.index("--directory") + 1])
    assert stat.S_IMODE(seed.stat().st_mode) == 0o700
    setup = seed / "setup.sh"
    assert stat.S_IMODE(setup.stat().st_mode) == 0o600
    assert stat.S_IMODE((work / "pi1-cred.txt").stat().st_mode) == 0o600
    content = setup.read_text()
    assert 'HOSTNAME="pi1.lan.buetow.org"' in content
    assert 'IPADDR="10.20.0.' in content
    assert "fixturePass1" in content and "ssh-ed25519 fixture-key" in content
    assert "__PW__" not in content and "__SSHKEY__" not in content
    # Authentication settings must remain as supplied by setup.sh.
    assert "PasswordAuthentication yes" in content
    state.write_text(json.dumps({"seed": str(seed), "pid": os.getpid()}))
    def stop(signum, frame):
        state.with_suffix(".stopped").touch()
        sys.exit(0)
    signal.signal(signal.SIGTERM, stop)
    print("fixture server ready", flush=True)
    while True:
        time.sleep(0.05)
elif tool == "expect":
    assert state.exists(), "seed server never became ready"
    if scenario.startswith("signal-"):
        os.kill(os.getppid(), getattr(signal, "SIG" + scenario[7:]))
    elif scenario == "expect-error":
        sys.exit(25)
    else:
        Path(os.environ["NBLOG"]).write_text("SETUP_OK\nhalt: halted\n")
elif tool == "curl":
    sys.exit(1)
else:
    raise AssertionError("unexpected image/VM command: " + tool)
'''


class SeedCleanupTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="netbsd-bake-test-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.work = self.root / "work with spaces"
        self.work.mkdir()
        self.bin = self.root / "bin"
        self.bin.mkdir()
        fake = self.bin / "fake-tool"
        fake.write_text(FAKE_TOOL)
        fake.chmod(0o755)
        for name in ("qemu-system-aarch64", "sha512sum", "gunzip", "gzip",
                     "openssl", "awk", "python3", "expect", "curl"):
            (self.bin / name).symlink_to(fake)

        self.state = self.root / "state.json"
        self.key = self.root / "key.pub"
        self.key.write_text("ssh-ed25519 fixture-key\n")
        firmware = self.root / "firmware.fd"
        firmware.touch()
        script = (HERE / "bake-golden.sh").read_text()
        # Redirect only the fixed firmware prerequisites into this fixture.
        for name in ("CODE", "VARSRC"):
            original = f"{name}=/usr/share/AAVMF/AAVMF_"
            lines = script.splitlines(keepends=True)
            script = "".join(f'{name}="{firmware}"\n' if line.startswith(original)
                             else line for line in lines)
        # The script finds gonf relative to itself: keep the layout.
        bake = self.root / "repo/f3s/pi-netbsd/bake"
        bake.mkdir(parents=True)
        (self.root / "repo/gonf").symlink_to(REPO / "gonf")
        self.script = bake / "bake-golden.sh"
        self.script.write_text(script)
        shutil.copyfile(HERE / "setup.sh", bake / "setup.sh")
        (self.work / "NetBSD-11.0-evbarm-aarch64-arm64.img.gz").touch()

    def run_bake(self, scenario="success", expected_status=0):
        env = dict(os.environ, PATH=f"{self.bin}:{os.environ['PATH']}",
                   SSHKEY_FILE=str(self.key), FIXTURE_SCENARIO=scenario,
                   FIXTURE_STATE=str(self.state), FIXTURE_WORK=str(self.work),
                   FIXTURE_AWK=shutil.which("awk"))
        result = subprocess.run(
            ["bash", str(self.script), "pi1", str(self.work)], env=env,
            capture_output=True, text=True, timeout=15,
        )
        self.assertEqual(result.returncode, expected_status,
                         result.stdout + result.stderr)
        self.assertNotIn(PASSWORD, result.stdout + result.stderr)
        self.assertEqual(list(self.work.glob(".seed-*")), [])
        if self.state.exists():
            data = json.loads(self.state.read_text())
            self.assertFalse(Path(data["seed"]).exists())
            self.assertTrue(self.state.with_suffix(".stopped").exists())
            with self.assertRaises(ProcessLookupError):
                os.kill(data["pid"], 0)
        return result

    def test_success_removes_seed_before_compressing(self):
        self.run_bake()
        credential = self.work / "pi1-cred.txt"
        self.assertEqual(credential.read_text(), PASSWORD + "\n")
        self.assertEqual(stat.S_IMODE(credential.stat().st_mode), 0o600)
        self.assertTrue((self.work / "netbsd-pi1-golden.img.gz").exists())

    def test_password_failure_cleans_seed_before_server_starts(self):
        self.run_bake("password-error", 23)
        self.assertFalse(self.state.exists())

    def test_render_failure_cleans_seed_before_server_starts(self):
        self.run_bake("render-error", 24)
        self.assertFalse(self.state.exists())

    def test_provisioning_failure_cleans_seed_and_server(self):
        self.run_bake("expect-error", 1)
        self.assertFalse((self.work / "netbsd-pi1-golden.img.gz").exists())

    def test_hup_cleans_seed_and_server(self):
        self.run_bake("signal-HUP", 129)

    def test_int_cleans_seed_and_server(self):
        self.run_bake("signal-INT", 130)

    def test_term_cleans_seed_and_server(self):
        self.run_bake("signal-TERM", 143)

    def test_existing_seed_directory_is_untouched(self):
        old = self.work / "seed-pi1"
        old.mkdir()
        sentinel = old / "setup.sh"
        sentinel.write_text("existing user file")
        self.run_bake()
        self.assertEqual(sentinel.read_text(), "existing user file")

    def test_existing_seed_symlink_is_untouched(self):
        victim = self.root / "user directory"
        victim.mkdir()
        sentinel = victim / "setup.sh"
        sentinel.write_text("existing user file")
        old = self.work / "seed-pi1"
        old.symlink_to(victim, target_is_directory=True)
        self.run_bake()
        self.assertEqual(old.readlink(), victim)
        self.assertEqual(sentinel.read_text(), "existing user file")

    def test_existing_dangling_seed_symlink_is_untouched(self):
        old = self.work / "seed-pi1"
        old.symlink_to(self.root / "missing")
        self.run_bake()
        self.assertTrue(old.is_symlink())
        self.assertFalse(old.exists())

    def test_existing_seed_file_is_untouched(self):
        old = self.work / "seed-pi1"
        old.write_text("existing user file")
        self.run_bake()
        self.assertEqual(old.read_text(), "existing user file")

    def test_existing_credential_symlink_does_not_overwrite_target(self):
        victim = self.root / "user file"
        victim.write_text("existing user file")
        credential = self.work / "pi1-cred.txt"
        credential.symlink_to(victim)
        self.run_bake()
        self.assertFalse(credential.is_symlink())
        self.assertEqual(victim.read_text(), "existing user file")

    def test_existing_credential_directory_fails_without_writing_inside(self):
        credential = self.work / "pi1-cred.txt"
        credential.mkdir()
        self.run_bake(expected_status=1)
        self.assertEqual(list(credential.iterdir()), [])


if __name__ == "__main__":
    unittest.main()
