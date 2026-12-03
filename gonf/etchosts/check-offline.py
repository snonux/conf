#!/usr/bin/env python3
"""Check the generated fleet files against the inventory and the live view.

Runs etchosts/gen into a temporary directory and requires byte equality with
the committed frontends/etc/hosts-fleet.inc and fleet-lan.inc (a stale
go generate fails), then asserts the fleet facts the old view checks covered:
no retired .recovery/10.98 names, .old only where the old address is still
held, the upstream router view, the AP on its Wi-Fi address only (i74),
the JetKVM leases and ULA only under explicit .lan6 names. Also checks that
gen refuses missing arguments and, where the gonf secrets exist, that the
lab-only extra names (aux.go) stay out of the generated files and that no
aux secret (pis/<host>/aux/..., triggerfish/aux/forward) or leak word
reaches a tracked file.
"""
from pathlib import Path
import re
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[2]
GONF = ROOT / 'gonf'
HOSTS = ROOT / 'frontends/etc/hosts-fleet.inc'
NSD = ROOT / 'frontends/var/nsd/zones/master/fleet-lan.inc'

with tempfile.TemporaryDirectory(prefix='etchosts-check-') as directory:
    hosts, nsd = Path(directory) / 'hosts', Path(directory) / 'nsd'
    subprocess.run(['go', 'run', './etchosts/gen', '-hosts', str(hosts), '-nsd', str(nsd)], cwd=GONF, check=True)
    # The aux hosts' extra names and addresses (etchosts/aux.go) are gonf
    # secrets for the lab view only: a fresh render of the public files must
    # not carry them. Checked where the git-ignored secrets exist; the
    # message names the secret's path, never its value.
    rendered = hosts.read_text() + nsd.read_text()
    for secret in sorted((GONF / 'secrets/pis').glob('*/aux/name')) + sorted((GONF / 'secrets/pis').glob('*/aux/address')):
        value = secret.read_text().strip()
        assert value and value not in rendered, f'{secret.relative_to(GONF)} reached a generated public file'
    assert hosts.read_bytes() == HOSTS.read_bytes(), 'hosts-fleet.inc stale: run go generate ./etchosts'
    assert nsd.read_bytes() == NSD.read_bytes(), 'fleet-lan.inc stale: run go generate ./etchosts'

# The aux values must not reach any tracked file of this public repository
# either: code, docs, fixtures and generated files alike. They are every
# secret below pis/<host>/aux/ (the names and addresses above, the service's
# files of rocky/auxservice.go, its token and marker): each file's whole
# content and, for a one-line file, that line and the value after its first
# "=" (token.env). Not single lines of longer files: their unit and config
# lines are common. Then the addresses of the router's aux forward
# (triggerfish/aux/forward, rendered only into the router's private
# profiles). An optional pis/<host>/aux/leak-words lists words, one per line,
# that no tracked file may contain as a whole word in any case; the words
# themselves would give the service away, so they stay in that secret.
# Checked where the secrets exist; the message names the secret's path only.
aux_values, leak_words = [], []
for secret in sorted(p for p in (GONF / 'secrets/pis').glob('*/aux/**/*') if p.is_file()):
    text = secret.read_text().strip()
    if secret.name == 'leak-words':
        leak_words += [(secret, word.strip().lower()) for word in text.splitlines() if word.strip()]
        continue
    values = {text}
    if '\n' not in text:
        values.add(text.partition('=')[2] if '=' in text else text)
    aux_values += [(secret, value) for value in sorted(values) if len(value) >= 6]
forward = GONF / 'secrets/triggerfish/aux/forward'
if forward.exists():
    for line in forward.read_text().splitlines():
        for word in line.split()[1:]:
            if not line.startswith('#') and word.count('.') == 3:
                aux_values.append((forward, word))
tracked = subprocess.run(['git', 'ls-files', '-z'], cwd=ROOT, check=True, capture_output=True).stdout.split(b'\0')
for path in filter(None, tracked):
    file = ROOT / path.decode()
    if not file.is_file():
        continue
    data = file.read_bytes()
    for secret, value in aux_values:
        assert value.encode() not in data, f'{secret.relative_to(GONF)} reached a tracked file'
    lower = data.lower()
    for secret, word in leak_words:
        assert not re.search(rb'\b' + re.escape(word.encode()) + rb'\b', lower), f'a word of {secret.relative_to(GONF)} is in {path.decode()}'

for args in ([], ['-hosts', 'x'], ['-nsd', 'x'], ['-hosts', 'x', '-nsd', 'y', 'extra']):
    p = subprocess.run(['go', 'run', './etchosts/gen', *args], cwd=GONF, capture_output=True)
    assert p.returncode != 0, args

rows = {}
for line in HOSTS.read_text().splitlines():
    fields = line.split()
    for name in fields[1:]:
        if '.wg0' in name:
            continue  # wg0 names carry one IPv4 and one IPv6 row each
        assert name not in rows, 'duplicate ' + name
        rows[name] = fields[0]
records = [line.split() for line in NSD.read_text().splitlines()]
fqdns = {r[0].rstrip('.'): r[4] for r in records}

assert not any('.recovery.' in n or n.endswith('.recovery.lan') for n in rows)
assert not any(ip.startswith('10.98.') for ip in rows.values())
old = sorted(n.split('.')[0] for n in fqdns if '.old.' in n)
assert old == ['freebsd', 'triggerfish'], old
assert rows['triggerfish'] == '192.168.1.2' and rows['triggerfish.lab.lan'] == '10.20.0.1'
assert rows['f0'] == '10.20.0.130' and rows['pi3'] == '10.20.0.128' and rows['f3s-storage-ha'] == '10.20.0.138'
assert rows['shelly1'] == '10.30.0.28' and rows['zen'] == '192.168.1.13'
assert rows['openwrt'] == '10.30.0.2' and rows['openwrt.new.lan'] == '10.30.0.2'
assert 'openwrt.old.lan' not in rows and '192.168.1.101' not in rows.values()
assert fqdns['openwrt.lan.buetow.org'] == '10.30.0.2' and '192.168.1.101' not in fqdns.values()
assert rows['jetkvm-46793b0d4c8d45d'] == '10.20.0.151' and rows['jetkvm-cee6ab4df2f88754'] == '10.20.0.198'
assert rows['pi0.lan6'] == 'fd02:ca0b:f1cb:20::125'
assert all(':' not in ip for n, ip in rows.items() if '.lan6' not in n), 'ULA outside .lan6'
assert all(n.endswith('.buetow.org') for n in fqdns) and not any(n.startswith('*') for n in fqdns)
assert all(r[1:4] in (['60', 'IN', 'A'], ['60', 'IN', 'AAAA']) for r in records)

print('PASS generated fleet files current; live view: no recovery names, .old only where held, router/AP/JetKVM/ULA rows')
