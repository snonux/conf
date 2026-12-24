#!/usr/bin/env python3
"""Exercise the real f3sctl-config helper with temporary paths.

Runs the script against files in a temporary directory, with id mocked.
Covers the ownership rules (legacy, candidate, adopted copy, custom refusal)
and the refusals (non-root, unknown action, symlinks, no live file).
"""
from pathlib import Path
import subprocess
import tempfile

SOURCE = (Path(__file__).resolve().parent / 'f3sctl-config').read_text()


def put(path, value, mode=0o644):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(value)
    path.chmod(mode)


with tempfile.TemporaryDirectory(prefix='conf-f3sctl-test-') as directory:
    base = Path(directory)
    state = base / 'state'
    uid = base / 'uid'
    put(uid, '0\n')
    put(base / 'bin/id', f'#!/bin/sh\ncat {uid}\n', 0o755)
    helper = base / 'f3sctl-config'
    script = SOURCE.replace('PATH=/sbin:', f'PATH={base}/bin:/sbin:')
    for old, new in {
        '/var/db/gonf-endpoint-migration': str(state),
        '/usr/local/etc/': str(base / 'local/etc') + '/',
    }.items():
        assert old in script
        script = script.replace(old, new)
    assert '/usr/local/etc/' not in script and '/var/' not in script
    put(helper, script, 0o755)

    def run(*args, ok=True):
        result = subprocess.run([str(helper), *args], text=True, capture_output=True, timeout=8)
        assert (result.returncode == 0) == ok, (args, result.returncode, result.stdout, result.stderr)
        assert 'secret' not in result.stdout + result.stderr
        return result

    put(uid, '1000\n')
    assert 'root required' in run('adopt', ok=False).stderr
    put(uid, '0\n')
    for args in ((), ('boot',), ('rollback',)):
        assert 'unknown action' in run(*args, ok=False).stderr

    etc = base / 'local/etc'
    live, candidate, legacy = etc / 'f3sctl.json', etc / 'f3sctl.json.gonf-candidate', etc / 'f3sctl.json.gonf-legacy'
    owned = state / 'controller-owned'
    put(legacy, '{"v":"legacy"}\n')
    put(candidate, '{"v":1}\n')
    run('apply', ok=False)  # no live file
    put(live, '{"v":"legacy"}\n', 0o640)
    run('apply')
    assert live.read_text() == '{"v":1}\n' and live.stat().st_mode & 0o777 == 0o640

    # An unedited live file survives a candidate update through adopt.
    # apply records what it published, so the next owner run is settled.
    assert owned.read_text() == '{"v":1}\n' and state.stat().st_mode & 0o777 == 0o700
    owned.unlink()
    run('adopt')
    assert owned.read_text() == '{"v":1}\n'
    put(candidate, '{"v":2}\n')
    run('apply')
    assert live.read_text() == '{"v":2}\n' and owned.read_text() == '{"v":2}\n'
    # Without adopt the same update is refused (old candidate is unowned).
    owned.unlink()
    put(candidate, '{"v":3}\n')
    assert 'custom controller settings' in run('apply', ok=False).stderr
    assert live.read_text() == '{"v":2}\n'

    # A custom (hand-edited) file is never adopted and stays refused.
    put(candidate, '{"v":2}\n')
    run('adopt')
    put(live, '{"v":"custom","secret":"x"}\n')
    run('adopt')
    assert owned.read_text() == '{"v":2}\n'
    put(candidate, '{"v":4}\n')
    run('apply', ok=False)
    assert live.read_text() == '{"v":"custom","secret":"x"}\n'

    # Symlinks are refused: live destination, adopted copy and state dir.
    live.unlink()
    target = base / 'elsewhere.json'
    put(target, '{"v":4}\n')
    live.symlink_to(target)
    run('apply', ok=False)
    assert target.read_text() == '{"v":4}\n'
    live.unlink()
    put(live, '{"v":"custom"}\n')
    owned.unlink()
    owned.symlink_to(live)
    run('apply', ok=False)
    owned.unlink()
    moved = base / 'state-real'
    state.rename(moved)
    state.symlink_to(moved)
    put(live, '{"v":4}\n')
    run('adopt', ok=False)
    assert not list(etc.glob('*.gonf.*')), 'temporary files left behind'

print('f3sctl-config offline checks passed')
