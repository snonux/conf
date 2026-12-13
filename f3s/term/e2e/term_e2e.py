#!/usr/bin/env python3
"""Live check of the f3s web terminal.

For https://term.f3s.buetow.org and https://term.f3s.lan.buetow.org this
script does the homelab-specific part and hands each name, pinned to the
address it resolved, to the generic checker of the public webterm repo
(e2e/webterm_e2e.py in $WEBTERM_DIR, default ~/git/webterm):

- DNS. The public name is queried at both authoritative masters
  (blowfish and fishfinger) and at the machine resolver. Either frontend
  may be the active one (the role alternates weekly and fails over), but
  every source must name the same one. Triggerfish
  unbound (Wi-Fi 10.30.0.1 and lab 10.20.0.1) must return both the A
  and the AAAA. do-ip6: no only stops that unbound from using IPv6 to
  reach a forwarder; it still answers AAAA. The LAN name uses the
  machine resolver, which answers *.f3s.lan.buetow.org with the CARP VIP.
- webterm_e2e.py checks the certificate, the unauthenticated 401, ttyd's
  token and websocket session, and the fish prompt. The basic-auth
  password comes from foostore through --password-command and is never
  printed. The typed command must show tmux, hx and gofumpt on PATH, sudo
  uid 0, and ~/git/dotfiles at Forgejo master.

Exit status is non-zero on any failure. --bad-password sends a dummy
password, which must fail at GET /token.

Gogios remains the passive 401 monitor. This script is the active check.
"""

import os
import re
import shlex
import subprocess
import sys

USER = 'paul'
PUBLIC_HOST = 'term.f3s.buetow.org'
LAN_HOST = 'term.f3s.lan.buetow.org'
# The two public frontends (gonf/frontends/data.go): name -> (A, AAAA).
# Both serve the zone. Which one the service records point at is not
# fixed: dns-failover.ksh alternates the active role weekly (fishfinger in
# odd UTC weeks, blowfish in even ones) and fails over to the healthy one.
# So either is right, as long as every DNS source names the same one.
FRONTENDS = {
    'blowfish': ('23.88.35.144', '2a01:4f8:c17:20f1::42'),
    'fishfinger': ('46.23.94.99', '2a03:6000:6f67:624::99'),
}
# CARP VIP. Pi-hole answers every *.f3s.lan.buetow.org name with it.
LAN_A = '10.20.0.138'
# Each frontend is also an authoritative server for the zone.
AUTHORITIES = tuple((name, addrs[0]) for name, addrs in sorted(FRONTENDS.items()))
# One unbound on triggerfish. Wi-Fi clients may query 10.30.0.1. The lab
# listener 10.20.0.1 accepts the lab LAN only; a laptop on wg2 is refused,
# so that query is made on the router. do-ip6: no does not suppress AAAA.
HOUSE_RESOLVERS = (
    ('wifi', '10.30.0.1'),
    ('lab', '10.20.0.1'),
)
FORGEJO = 'git@code.f3s.buetow.org:snonux/dotfiles.git'
SECRET = 'pass/term.f3s.buetow.org.txt'
WEBTERM_DIR = os.environ.get('WEBTERM_DIR', os.path.expanduser('~/git/webterm'))
CHECKER = os.path.join(WEBTERM_DIR, 'e2e', 'webterm_e2e.py')
# Typed at the fish prompt. Each line of output is matched by an --expect.
SHELL_CMD = (
    'command -v tmux hx gofumpt; '
    'git -C ~/git/dotfiles rev-parse HEAD; '
    'sudo -n true && sudo -n id -u'
)


class CheckFailed(Exception):
    """One check failed. The message is safe to print."""


class ResolverUnreachable(CheckFailed):
    """The resolver did not accept a query from this machine."""


def _password_command():
    """The foostore read webterm_e2e.py runs; it prints only the password."""
    return shlex.join([
        'foostore', 'read', '--backend', 'keepass', '--exact',
        '--raw', '--non-interactive', '--field', 'Password', '--', SECRET,
    ])


def _forgejo_master():
    # -F /dev/null: ~/.ssh/config sends *.buetow.org to port 2. Forgejo
    # SSH is 2022. BatchMode so a missing key fails instead of prompting.
    ssh = (
        'ssh -F /dev/null -p 2022 -o BatchMode=yes '
        '-o StrictHostKeyChecking=accept-new'
    )
    proc = subprocess.run(
        ['git', '-c', 'core.sshCommand=' + ssh, 'ls-remote', FORGEJO,
         'refs/heads/master'],
        check=False, capture_output=True, text=True,
    )
    if proc.returncode != 0:
        err = proc.stderr.strip() or 'git ls-remote failed'
        raise CheckFailed('Forgejo master lookup failed: %s' % err)
    fields = proc.stdout.split()
    if len(fields) < 1 or not re.fullmatch(r'[0-9a-f]{40}', fields[0]):
        raise CheckFailed('Forgejo master lookup returned no commit')
    return fields[0]


def _dig(name, server, rdtype='A'):
    cmd = ['dig', '+time=3', '+tries=1', '+short', rdtype, name]
    if server:
        cmd.append('@' + server)
    proc = subprocess.run(cmd, check=False, capture_output=True, text=True)
    if proc.returncode != 0:
        where = server or 'the local resolver'
        # dig writes "connection refused" on stdout, not stderr.
        err = (proc.stderr + proc.stdout).strip() or 'dig failed'
        if 'no servers could be reached' in err or 'connection refused' in err:
            raise ResolverUnreachable(
                'dig %s %s at %s failed: %s' % (rdtype, name, where, err)
            )
        raise CheckFailed('dig %s %s at %s failed: %s' % (rdtype, name, where, err))
    return _addrs(proc.stdout, rdtype)


def _addrs(text, rdtype):
    if rdtype == 'A':
        pattern = r'\d+\.\d+\.\d+\.\d+'
    else:
        pattern = r'(?i)[0-9a-f:]*:[0-9a-f:]*'
    return [
        line.strip() for line in text.splitlines()
        if re.fullmatch(pattern, line.strip())
    ]


def _resolve(host, kind):
    if kind == 'lan':
        addrs = _dig(host, None)
        if addrs != [LAN_A]:
            got = ', '.join(addrs) if addrs else 'no A'
            raise CheckFailed('%s: DNS returned %s, expected %s' % (host, got, LAN_A))
        print('%s: DNS A %s' % (host, LAN_A))
        return LAN_A
    active = _active_frontend(host)
    want_a, want_aaaa = FRONTENDS[active]
    for label, server in HOUSE_RESOLVERS:
        _expect_house(host, label, server, want_a, want_aaaa)
    stub = _dig(host, None)
    if stub != [want_a]:
        got = ', '.join(stub) if stub else 'no A'
        raise CheckFailed(
            '%s: local resolver returned %s, expected %s (%s is active)'
            % (host, got, want_a, active)
        )
    print('%s: DNS A %s (%s active) at authorities, house resolvers, and the stub'
          % (host, want_a, active))
    return want_a


def _active_frontend(host):
    """Names the frontend both authorities publish for host.

    The first authority's answer decides; it must be a frontend address,
    and the other authority must publish the same one. A disagreement is a
    split (one frontend promoted itself), not a normal weekly swap.
    """
    by_addr = {addrs[0]: name for name, addrs in FRONTENDS.items()}
    active = None
    for name, server in AUTHORITIES:
        addrs = _dig(host, server)
        got = ', '.join(addrs) if addrs else 'no A'
        if len(addrs) != 1 or addrs[0] not in by_addr:
            raise CheckFailed(
                '%s: %s (%s) returned %s, which is not a frontend address'
                % (host, name, server, got)
            )
        if active is None:
            active = by_addr[addrs[0]]
        elif by_addr[addrs[0]] != active:
            raise CheckFailed(
                '%s: %s (%s) returned %s, but %s is active at the other authority'
                % (host, name, server, got, active)
            )
    return active


def _expect_house(host, label, server, want_a, want_aaaa):
    # PF refuses the laptop's wg2 path to 10.20.0.1:53. Ask triggerfish,
    # which owns that listener, instead of treating the refusal as NXDOMAIN.
    # A non-recursive query is REFUSED with an empty answer; that is not
    # a missing record. These queries leave RD on. Both records must be
    # the active frontend's: a resolver still caching the other one after
    # a role swap sends some clients to the wrong frontend.
    for rdtype, want in (('A', want_a), ('AAAA', want_aaaa)):
        try:
            addrs = _dig(host, server, rdtype)
            via = server
        except ResolverUnreachable:
            if server != '10.20.0.1':
                raise
            addrs = _dig_on_router(host, server, rdtype)
            via = 'triggerfish %s' % server
        if addrs != [want]:
            got = ', '.join(addrs) if addrs else 'no ' + rdtype
            raise CheckFailed(
                '%s: %s unbound (%s) returned %s, expected %s'
                % (host, label, via, got, want)
            )
        print('%s: %s unbound %s %s %s' % (host, label, via, rdtype, want))


def _dig_on_router(name, server, rdtype):
    proc = subprocess.run(
        [
            'ssh', '-b', '10.99.0.2',
            '-o', 'BatchMode=yes',
            '-o', 'HostKeyAlias=triggerfish.lan',
            '-o', 'ConnectTimeout=10',
            'paul@10.99.0.1',
            'dig', '+time=3', '+tries=1', '+short', rdtype, name, '@' + server,
        ],
        check=False, capture_output=True, text=True,
    )
    if proc.returncode != 0:
        err = (proc.stderr + proc.stdout).strip() or 'ssh dig failed'
        raise CheckFailed(
            'dig %s %s at %s on triggerfish failed: %s' % (rdtype, name, server, err)
        )
    return _addrs(proc.stdout, rdtype)


def _check_host(host, kind, bad, forgejo):
    """Resolves host the homelab way, then runs the generic session check."""
    ip = _resolve(host, kind)
    cmd = [
        sys.executable, CHECKER, 'https://' + host,
        '--connect', ip, '--user', USER,
        '--password-command', _password_command(),
        '--run', SHELL_CMD,
        # sudo -n id -u: a password prompt never prints this line.
        '--expect', '0', '--expect', forgejo,
    ]
    for tool in ('tmux', 'hx', 'gofumpt'):
        cmd += ['--expect', r'/\S*/' + tool]
    if bad:
        cmd.append('--bad-password')
    if subprocess.run(cmd, check=False).returncode != 0:
        raise CheckFailed('%s: webterm session check failed' % host)


def main(argv):
    # Line-buffer even when just or a pipe captures stdout, so a failure
    # line is not printed ahead of the checks that already passed.
    sys.stdout.reconfigure(line_buffering=True)
    if argv[1:] not in ([], ['--bad-password']):
        print('usage: term_e2e.py [--bad-password]', file=sys.stderr)
        return 2
    if not os.path.isfile(CHECKER):
        print('term-e2e: %s not found; set WEBTERM_DIR' % CHECKER, file=sys.stderr)
        return 2
    bad = argv[1:] == ['--bad-password']
    try:
        forgejo = _forgejo_master()
        _check_host(PUBLIC_HOST, 'public', bad, forgejo)
        _check_host(LAN_HOST, 'lan', bad, forgejo)
    except CheckFailed as exc:
        print('term-e2e: %s' % exc, file=sys.stderr)
        return 1
    print('term-e2e: ok')
    return 0


if __name__ == '__main__':
    sys.exit(main(sys.argv))
