#!/usr/bin/env python3
"""Live check of the f3s web terminal.

For https://term.f3s.buetow.org and https://term.f3s.lan.buetow.org:

- DNS. The public name is queried at both authoritative masters
  (blowfish and fishfinger) and at the machine resolver. Triggerfish
  unbound (Wi-Fi 10.30.0.1 and lab 10.20.0.1) must return both the A
  and the AAAA. do-ip6: no only stops that unbound from using IPv6 to
  reach a forwarder; it still answers AAAA. The LAN name uses the
  machine resolver, which answers *.f3s.lan.buetow.org with the CARP VIP.
- The certificate covers the name and is inside its validity window.
- GET / without credentials is 401.
- The basic-auth password comes from foostore and is never printed.
  GET /token, then a /ws upgrade (subprotocol tty) and ttyd's init JSON
  frame. Fish's terminal probes are answered, then the script waits for
  a prompt and runs the tool, passwordless-sudo, and dotfiles checks.

Exit status is non-zero on any failure. --bad-password skips foostore
and sends a dummy password, which must fail at GET /token.

Gogios remains the passive 401 monitor. This script is the active check.
"""

import base64
import hashlib
import json
import os
import re
import socket
import ssl
import struct
import subprocess
import sys
import time

USER = 'paul'
PUBLIC_HOST = 'term.f3s.buetow.org'
LAN_HOST = 'term.f3s.lan.buetow.org'
# fishfinger is the frontend master (gonf/frontends/data.go). Both
# frontends serve the zone; the A record follows the master address.
PUBLIC_A = '46.23.94.99'
PUBLIC_AAAA = '2a03:6000:6f67:624::99'
# CARP VIP. Pi-hole answers every *.f3s.lan.buetow.org name with it.
LAN_A = '10.20.0.138'
AUTHORITIES = (
    ('blowfish', '23.88.35.144'),
    ('fishfinger', '46.23.94.99'),
)
# One unbound on triggerfish. Wi-Fi clients may query 10.30.0.1. The lab
# listener 10.20.0.1 accepts the lab LAN only; a laptop on wg2 is refused,
# so that query is made on the router. do-ip6: no does not suppress AAAA.
HOUSE_RESOLVERS = (
    ('wifi', '10.30.0.1'),
    ('lab', '10.20.0.1'),
)
FORGEJO = 'git@code.f3s.buetow.org:snonux/dotfiles.git'
SECRET = 'pass/term.f3s.buetow.org.txt'
WS_GUID = '258EAFA5-E914-47DA-95CA-C5AB0DC85B11'
SHELL_CMD = (
    b'command -v tmux hx gofumpt; '
    b'git -C ~/git/dotfiles rev-parse HEAD; '
    b'sudo -n true && sudo -n id -u; '
    b'echo TERM_E2E_DONE\r'
)


class CheckFailed(Exception):
    """One check failed. The message is safe to print."""


class ResolverUnreachable(CheckFailed):
    """The resolver did not accept a query from this machine."""


def _password(bad):
    if bad:
        return b'term-e2e-bad-password'
    proc = subprocess.run(
        [
            'foostore', 'read', '--backend', 'keepass', '--exact',
            '--raw', '--non-interactive', '--field', 'Password', '--',
            SECRET,
        ],
        check=False, capture_output=True,
    )
    if proc.returncode != 0:
        err = proc.stderr.decode('utf-8', 'replace').strip()
        raise CheckFailed('foostore read %s failed: %s' % (SECRET, err))
    secret = proc.stdout
    if secret.endswith(b'\n'):
        secret = secret[:-1]
    if secret == b'':
        raise CheckFailed('foostore read %s returned an empty password' % SECRET)
    return secret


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
    for name, server in AUTHORITIES:
        addrs = _dig(host, server)
        if addrs != [PUBLIC_A]:
            got = ', '.join(addrs) if addrs else 'no A'
            raise CheckFailed(
                '%s: %s (%s) returned %s, expected %s'
                % (host, name, server, got, PUBLIC_A)
            )
    for label, server in HOUSE_RESOLVERS:
        _expect_house(host, label, server)
    stub = _dig(host, None)
    if stub != [PUBLIC_A]:
        got = ', '.join(stub) if stub else 'no A'
        raise CheckFailed(
            '%s: local resolver returned %s, expected %s' % (host, got, PUBLIC_A)
        )
    print('%s: DNS A %s at authorities, house resolvers, and the stub' % (host, PUBLIC_A))
    return PUBLIC_A


def _expect_house(host, label, server):
    # PF refuses the laptop's wg2 path to 10.20.0.1:53. Ask triggerfish,
    # which owns that listener, instead of treating the refusal as NXDOMAIN.
    # A non-recursive query is REFUSED with an empty answer; that is not
    # a missing record. These queries leave RD on.
    for rdtype, want in (('A', PUBLIC_A), ('AAAA', PUBLIC_AAAA)):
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


def _connect(host, ip):
    # http/1.1 only. An h2 ALPN result cannot carry the websocket upgrade.
    ctx = ssl.create_default_context()
    ctx.set_alpn_protocols(['http/1.1'])
    raw = socket.create_connection((ip, 443), timeout=20)
    try:
        ss = ctx.wrap_socket(raw, server_hostname=host)
    except ssl.SSLError as exc:
        raw.close()
        raise CheckFailed('%s: TLS failed: %s' % (host, exc)) from exc
    ss.settimeout(20)
    return ss


def _check_cert(host, ss):
    cert = ss.getpeercert()
    now = time.time()
    start = ssl.cert_time_to_seconds(cert['notBefore'])
    end = ssl.cert_time_to_seconds(cert['notAfter'])
    if now < start or now >= end:
        raise CheckFailed(
            '%s: certificate not valid now (notBefore %s, notAfter %s)'
            % (host, cert['notBefore'], cert['notAfter'])
        )
    sans = [v for kind, v in cert.get('subjectAltName', ()) if kind == 'DNS']
    print('%s: cert ok, notAfter %s, SAN %s' % (host, cert['notAfter'], ', '.join(sans)))


def _request(ss, host, path, auth):
    headers = [
        'GET %s HTTP/1.1' % path,
        'Host: %s' % host,
        'User-Agent: term-e2e',
        'Accept: application/json, */*',
        'Connection: close',
    ]
    if auth:
        headers.append('Authorization: Basic %s' % auth)
    ss.sendall(('\r\n'.join(headers) + '\r\n\r\n').encode())
    buf = b''
    while b'\r\n\r\n' not in buf:
        chunk = ss.recv(8192)
        if not chunk:
            break
        buf += chunk
        if len(buf) > 65536:
            break
    if b'\r\n\r\n' not in buf:
        raise CheckFailed('%s: short HTTP response for %s' % (host, path))
    head, body = buf.split(b'\r\n\r\n', 1)
    lines = head.decode('iso-8859-1').split('\r\n')
    parts = lines[0].split(' ')
    if len(parts) < 2 or not parts[1].isdigit():
        raise CheckFailed('%s: bad status line for %s' % (host, path))
    code = int(parts[1])
    fields = {}
    for line in lines[1:]:
        if ':' in line:
            key, value = line.split(':', 1)
            fields[key.lower()] = value.strip()
    body = _read_body(ss, body, fields)
    return code, body


def _read_body(ss, body, fields):
    if 'content-length' in fields:
        need = int(fields['content-length'])
        while len(body) < need:
            chunk = ss.recv(8192)
            if not chunk:
                break
            body += chunk
        return body[:need]
    ss.settimeout(2)
    try:
        while len(body) < 200000:
            chunk = ss.recv(8192)
            if not chunk:
                break
            body += chunk
    except socket.timeout:
        pass
    return body


def _token(host, body):
    # ttyd is started without -c. Traefik already enforced basic auth, so
    # /token answers {"token": ""} and the init frame sends that string.
    try:
        data = json.loads(body.decode())
    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise CheckFailed('%s: GET /token was not JSON' % host) from exc
    if not isinstance(data, dict) or 'token' not in data:
        raise CheckFailed('%s: GET /token JSON had no token' % host)
    token = data['token']
    if not isinstance(token, str):
        raise CheckFailed('%s: GET /token JSON had no token' % host)
    return token


def _send_frame(ss, opcode, payload):
    mask = os.urandom(4)
    header = bytearray([0x80 | opcode])
    length = len(payload)
    if length < 126:
        header.append(0x80 | length)
    elif length < 65536:
        header.append(0x80 | 126)
        header += struct.pack('!H', length)
    else:
        header.append(0x80 | 127)
        header += struct.pack('!Q', length)
    header += mask
    masked = bytes(byte ^ mask[i % 4] for i, byte in enumerate(payload))
    ss.sendall(bytes(header) + masked)


def _take(ss, buf, n):
    while len(buf) < n:
        chunk = ss.recv(4096)
        if not chunk:
            raise CheckFailed('websocket closed')
        buf += chunk
    out = bytes(buf[:n])
    del buf[:n]
    return out


def _read_frame(ss, buf):
    first, second = _take(ss, buf, 2)
    opcode = first & 0x0F
    length = second & 0x7F
    if length == 126:
        length = struct.unpack('!H', _take(ss, buf, 2))[0]
    elif length == 127:
        length = struct.unpack('!Q', _take(ss, buf, 8))[0]
    if second & 0x80:
        mask = _take(ss, buf, 4)
        raw = _take(ss, buf, length)
        data = bytes(byte ^ mask[i % 4] for i, byte in enumerate(raw))
    else:
        data = _take(ss, buf, length)
    return opcode, data


def _open_ws(host, ip, auth):
    ss = _connect(host, ip)
    key = base64.b64encode(os.urandom(16)).decode()
    req = (
        'GET /ws HTTP/1.1\r\n'
        'Host: %s\r\n'
        'Upgrade: websocket\r\n'
        'Connection: Upgrade\r\n'
        'Sec-WebSocket-Key: %s\r\n'
        'Sec-WebSocket-Version: 13\r\n'
        'Sec-WebSocket-Protocol: tty\r\n'
        'Authorization: Basic %s\r\n'
        '\r\n'
    ) % (host, key, auth)
    ss.sendall(req.encode())
    buf = bytearray()
    while b'\r\n\r\n' not in buf:
        chunk = ss.recv(4096)
        if not chunk:
            ss.close()
            raise CheckFailed('%s: websocket closed before upgrade' % host)
        buf += chunk
        if len(buf) > 65536:
            ss.close()
            raise CheckFailed('%s: websocket upgrade header too long' % host)
    head, rest = bytes(buf).split(b'\r\n\r\n', 1)
    status = head.split(b'\r\n', 1)[0].decode('iso-8859-1')
    if ' 101 ' not in status:
        ss.close()
        raise CheckFailed('%s: websocket upgrade %s' % (host, status))
    if b'sec-websocket-protocol: tty' not in head.lower():
        ss.close()
        raise CheckFailed('%s: server did not accept subprotocol tty' % host)
    expect = base64.b64encode(
        hashlib.sha1((key + WS_GUID).encode()).digest()
    ).decode()
    if expect.encode() not in head:
        ss.close()
        raise CheckFailed('%s: websocket accept mismatch' % host)
    return ss, bytearray(rest)


def _csi(buf):
    for index in range(2, len(buf)):
        byte = buf[index]
        if 0x40 <= byte <= 0x7E:
            seq = buf[:index + 1]
            return _csi_reply(seq), index + 1
        if index > 64:
            return b'', index
    return None, 0


def _csi_reply(seq):
    # Primary DA, secondary DA, and XTVERSION. Anything else is consumed
    # so a later query is not stuck behind it.
    if seq.endswith(b'c') and b'>' not in seq:
        return b'\x1b[?1;2c'
    if seq.endswith(b'c'):
        return b'\x1b[>0;0;0c'
    if seq.endswith(b'>0q'):
        return b'\x1bP>|xterm(1)\x1b\\'
    return b''


def _terminated(buf, start):
    # OSC and DCS end on BEL or ST. (None, 0) means the terminator has
    # not arrived yet and the caller must wait for more bytes.
    bel = buf.find(b'\x07', start)
    st = buf.find(b'\x1b\\', start)
    ends = [pos for pos in (bel, st) if pos >= 0]
    if not ends:
        if len(buf) > 512:
            return b'', 512
        return None, 0
    end = min(ends)
    width = 1 if end == bel else 2
    return buf[start:end], end + width


def _osc(buf):
    body, consumed = _terminated(buf, 2)
    if consumed == 0:
        return None, 0
    if body in (b'10;?', b'11;?'):
        kind = body[:2]
        reply = b'\x1b]' + kind + b';rgb:0000/0000/0000\x07'
        return reply, consumed
    return b'', consumed


def _dcs(buf):
    body, consumed = _terminated(buf, 2)
    if consumed == 0:
        return None, 0
    # XTGETTCAP. 0+r means the capability is absent, which lets fish
    # move on. A missing reply is what makes the prompt wait.
    if body.startswith(b'+q') and re.fullmatch(rb'[0-9A-Fa-f]*', body[2:]):
        return b'\x1bP0+r' + body[2:] + b'\x1b\\', consumed
    return b'', consumed


def _next_reply(buf):
    start = buf.find(b'\x1b')
    if start < 0:
        return None, 0
    if start > 0:
        return b'', start
    if len(buf) < 2:
        return None, 0
    kind = buf[1:2]
    if kind == b'[':
        return _csi(buf)
    if kind == b']':
        return _osc(buf)
    if kind == b'P':
        return _dcs(buf)
    return b'', 2


class _Probe:
    """Answers the terminal queries fish sends before it draws a prompt."""

    def __init__(self):
        self.pending = b''

    def feed(self, data):
        self.pending += data
        replies = []
        while self.pending:
            reply, end = _next_reply(self.pending)
            if end == 0:
                if b'\x1b' not in self.pending:
                    self.pending = b''
                break
            if reply:
                replies.append(reply)
            self.pending = self.pending[end:]
        return replies


def _plain(data):
    text = data.decode('utf-8', 'replace')
    text = re.sub(r'\x1b\[[0-?]*[ -/]*[@-~]', '', text)
    text = re.sub(r'\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)', '', text)
    text = re.sub(r'\x1bP.*?\x1b\\', '', text)
    return text


def _send_input(ss, data):
    # ttyd input is a binary frame whose first byte is the command '0'.
    _send_frame(ss, 2, b'0' + data)


def _check_shell_output(host, plain, forgejo):
    # The typed command contains the marker text. Only a line of its own
    # means the echo has finished and the command printed it.
    done = re.search(r'(?m)^TERM_E2E_DONE\s*$', plain)
    if done is None:
        raise CheckFailed('%s: shell command did not finish' % host)
    before = plain[:done.start()]
    paths = {}
    head = None
    sudo_root = False
    for line in before.splitlines():
        line = line.strip()
        name = line.rsplit('/', 1)[-1]
        if line.startswith('/') and name in ('tmux', 'hx', 'gofumpt'):
            paths[name] = line
        if re.fullmatch(r'[0-9a-f]{40}', line):
            head = line
        # sudo -n id -u. A password prompt never prints this line.
        if line == '0':
            sudo_root = True
    missing = [name for name in ('tmux', 'hx', 'gofumpt') if name not in paths]
    if missing:
        raise CheckFailed(
            '%s: command -v did not print a path for %s'
            % (host, ', '.join(missing))
        )
    if head is None:
        raise CheckFailed('%s: git rev-parse did not print a commit' % host)
    if head != forgejo:
        raise CheckFailed(
            '%s: dotfiles HEAD %s != Forgejo master %s' % (host, head, forgejo)
        )
    if not sudo_root:
        raise CheckFailed('%s: sudo -n id -u did not print 0' % host)
    print('%s: fish prompt, tools on PATH, sudo uid 0, dotfiles %s' % (host, head))


def _shell(host, ip, auth, token, forgejo):
    ss, rest = _open_ws(host, ip, auth)
    try:
        # Wide enough that the check command is one line. A wrap would put
        # the done marker at column 0 in the echo, before the command runs.
        init = json.dumps({'AuthToken': token, 'columns': 200, 'rows': 24})
        # Text frame, same as ttyd's browser client. Later input is binary.
        _send_frame(ss, 1, init.encode())
        _read_session(host, ss, rest, forgejo)
    finally:
        ss.close()


def _read_session(host, ss, rest, forgejo):
    buf = bytearray(rest)
    output = bytearray()
    probe = _Probe()
    deadline = time.monotonic() + 30
    sent_enter = False
    sent_cmd = False
    while time.monotonic() < deadline:
        ss.settimeout(1)
        try:
            opcode, data = _read_frame(ss, buf)
        except socket.timeout:
            if output and not sent_enter and not sent_cmd:
                _send_input(ss, b'\r')
                sent_enter = True
            continue
        except CheckFailed as exc:
            raise CheckFailed('%s: %s' % (host, exc)) from exc
        if opcode == 0x8:
            raise CheckFailed('%s: ttyd closed the socket' % host)
        if opcode == 0x9:
            _send_frame(ss, 0xA, data)
            continue
        if opcode != 0x2 or not data or data[:1] != b'0':
            continue
        output += data[1:]
        if not sent_cmd:
            for reply in probe.feed(data[1:]):
                _send_input(ss, reply)
        plain = _plain(bytes(output))
        if not sent_cmd and '~>' in plain:
            _send_input(ss, SHELL_CMD)
            sent_cmd = True
            deadline = time.monotonic() + 20
        if sent_cmd and re.search(r'(?m)^TERM_E2E_DONE\s*$', plain):
            _check_shell_output(host, plain, forgejo)
            return
    if sent_cmd:
        raise CheckFailed('%s: timed out waiting for the shell command' % host)
    raise CheckFailed('%s: timed out waiting for a fish prompt' % host)


def _check_host(host, kind, password, forgejo):
    ip = _resolve(host, kind)
    basic = base64.b64encode(b'%s:%s' % (USER.encode(), password)).decode()
    ss = _connect(host, ip)
    try:
        _check_cert(host, ss)
        code, _body = _request(ss, host, '/', None)
    finally:
        ss.close()
    if code != 401:
        raise CheckFailed(
            '%s: unauthenticated GET / returned %d, expected 401' % (host, code)
        )
    print('%s: unauthenticated GET / is 401' % host)
    ss = _connect(host, ip)
    try:
        code, body = _request(ss, host, '/token', basic)
    finally:
        ss.close()
    if code != 200:
        raise CheckFailed('%s: GET /token returned %d' % (host, code))
    _shell(host, ip, basic, _token(host, body), forgejo)


def main(argv):
    # Line-buffer even when just or a pipe captures stdout, so a failure
    # line is not printed ahead of the checks that already passed.
    sys.stdout.reconfigure(line_buffering=True)
    if argv[1:] not in ([], ['--bad-password']):
        print('usage: term_e2e.py [--bad-password]', file=sys.stderr)
        return 2
    try:
        password = _password(argv[1:] == ['--bad-password'])
        forgejo = _forgejo_master()
        _check_host(PUBLIC_HOST, 'public', password, forgejo)
        _check_host(LAN_HOST, 'lan', password, forgejo)
    except CheckFailed as exc:
        print('term-e2e: %s' % exc, file=sys.stderr)
        return 1
    print('term-e2e: ok')
    return 0


if __name__ == '__main__':
    sys.exit(main(sys.argv))
