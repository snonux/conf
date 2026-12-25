# Unattended upgrades

Automatic package and security updates on every managed host, deployed by
gonf. Scripts live in `frontends/scripts/`, recipes in `gonf/{openbsd,netbsd,rocky,freebsd}/`.
Every script logs to `/var/log/unattended-upgrade.log` (root, 0600, rotated by
newsyslog or logrotate), takes the lock `/var/run/unattended-upgrade.lock`
(stale after 2 h), and restarts the daemons in `/etc/unattended-upgrade-services`
(`gonf/<os>/assets/unattended-upgrade-services`) after updates.

The custom repo `pkgrepo.f3s.buetow.org` sits on k3s, which is often powered
off. relayd then serves an HTTP 200 "Server turned off" page. Every update
script probes for it, skips the fleet packages (dtail, gogios, f3sctl) with a
WARNING and still applies official updates. That is expected, not a failure.
Repository-unavailable notices stay in the local log and do not generate
cron email. OpenBSD defers its full package audit until the repository is
available; a skipped audit is logged explicitly and is never marked clean.

| Hosts | Script | Trigger | gonf |
|---|---|---|---|
| blowfish, fishfinger (OpenBSD) | `/usr/local/sbin/unattended-upgrade` | root cron, 4 jobs, 0-20 min jitter | `frontends_script`, `frontends_services`, `frontends_cron`, `frontends_newsyslog` |
| pi0, pi1 (NetBSD) | `/usr/local/sbin/unattended-upgrade-netbsd` | root cron, 2 jobs, jitter | `pis_netbsd` |
| pi2, pi3, r0-r2 (Rocky) | `/usr/local/sbin/unattended-upgrade-rocky daily` | systemd timer, hourly, once-per-day stamp, no jitter | `rocky` |
| f0-f3 (FreeBSD) | `/usr/local/sbin/unattended-upgrade-freebsd daily` | root cron, hourly, once-per-day stamp | `freebsd` |

Deploy:

```sh
./gonf.sh cluster frontends frontends_script frontends_services frontends_cron frontends_newsyslog
./gonf.sh cluster netbsd-pis pis_netbsd
./gonf.sh cluster rocky-all rocky
./gonf.sh cluster freebsd-hosts freebsd
./gonf.sh -privilege=doas plan -o /tmp/plan frontends_script   # inspect /tmp/plan/plan.jsonl, no apply
```

A second identical run must report 0 changed. Manual runs on a tty skip the
jitter: `ssh -p 2 -tt rex@<host> 'doas -n /usr/local/sbin/unattended-upgrade <mode>'`.

## OpenBSD frontends

| Mode | blowfish | fishfinger | Does |
|---|---|---|---|
| `base` | 06:10 | 22:10 | `syspatch`, re-run after syspatch updates itself |
| `pkgs` | 06:40 | 22:40 | `pkg_add -Iu`, custom repo probe-gated, restarts listed daemons unless only `quirks` changed |
| `audit` | 07:05 | 23:05 | read-only `pkg_add -Iun` against fresh metadata; clean or custom-repo-unavailable skips logged quietly; findings or errors mail root and exit non-zero |
| `reboot` | 07:35 | 23:35 | reboots only when `what /bsd` differs from `sysctl -n kern.version` |

Hours come from `openbsd.UnattendedSchedule` (host data) in `gonf/cluster/cluster.go`.
`base`, `pkgs` and `reboot` run only while the partner frontend passes the
`https://<partner>.buetow.org/index.txt` "Welcome to <partner>" check over
IPv4 and IPv6 (same as `dns-failover.ksh`); `audit` is never gated. Output is
mailed to root by cron; expected custom-repository outages are log-only.
Restart list: relayd
httpd nsd smtpd sshd inetd uptimed node_exporter dserver.

| Log line | Meaning |
|---|---|
| nothing | clean no-op |
| `syspatch applied base patches:` | patched; a kernel patch reboots at the next `reboot` slot |
| `pkg_add -u updated:` | packages updated, restarts follow |
| `package audit clean` | fine, not mailed |
| `package audit SKIPPED` | custom repo unavailable; full audit deferred, not mailed |
| `package audit found ...` / `package audit FAILED ...` | investigate |
| `WARNING: https://pkgrepo... not operational` (+ `rc=1 with the custom repo skipped`) | k3s asleep, custom packages deferred; log-only unless other changes or errors need reporting |
| `skipped <mode>: partner <host> not operational` | retried next window |
| `pkg_add -u FAILED` / `syspatch FAILED` | investigate |
| `rebooting to activate the patched kernel` | check uptime and kernel afterwards |

Health check per host:

```sh
ssh -p 2 -o BatchMode=yes rex@<host> '
  doas -n sha256 -q /usr/local/sbin/unattended-upgrade     # vs sha256sum frontends/scripts/unattended-upgrade.sh
  doas -n crontab -l -u root | grep -A1 "BEGIN GONF"
  doas -n syspatch -c | wc -l
  doas -n tail -20 /var/log/unattended-upgrade.log'
```

Runbook:

- EOL / "release not supported" from syspatch: time for an attended
  `doas sysupgrade` (new release around April and October). `pkgs` picks up
  the new tree afterwards; one transient failure on release day is normal.
- `pkg_add` dependency conflict: run `doas pkg_add -Iu` interactively.
- Rollback: `syspatch -r` (latest patch, cumulative), tarballs in
  `/var/syspatch`, `/etc` copies in `/var/backups`.
- Daemon kept old code: compare `/etc/unattended-upgrade-services` with
  `rcctl ls on`.
- Disable: drop the cron jobs (gonf) and the script.
- Mail path: cron, root alias, Proton mailbox.

## NetBSD pi0/pi1

`pkgs` (pi0 02:10, pi1 22:10): `pkgin -y upgrade`, then
`PKG_PATH=https://pkgrepo.f3s.buetow.org/netbsd/11.0/packages/aarch64/ pkg_add -u dtail f3sctl`
(probe-gated; bare stems, pkgin never sees the custom repo), restarts
bozohttpd wireguard npf uptimed dserver sshd. `reboot` (02:50 / 22:50):
when `what /netbsd` differs from `sysctl -n kern.version` (don't use
`dmesg.boot` line 1 on NetBSD).

Both modes need the partner Pi serving the static-site marker on
`http://piN.lan.buetow.org/` (names from `/etc/hosts`). No base-system
updates: those are manual `sysupgrade` runs (see
[`f3s/pi-netbsd/README.md`](../../f3s/pi-netbsd/README.md)). No MTA on the Pis:
read the log. The script sets `PATH` to include `/usr/pkg/bin:/usr/pkg/sbin:/sbin`
because root's non-interactive PATH lacks them.

`netbsd-vuln-audit` (pi0 03:40, pi1 23:40; `pis_netbsd_vuln_audit_*`):
`pkg_admin audit` with a fresh pkg-vulnerabilities list, plus the release
against netbsd.org "Supported Releases" and NetBSD-SA advisories. State in
`/var/db/netbsd-vuln-audit`. Result OK / VULNERABLE (steady state, exit 0,
new findings logged as warnings against a baseline) / UNKNOWN (coverage
broken, exit 3). Lines go to the shared log (tag `vuln-audit:`) and syslog.
Re-baseline: delete `findings` in the state dir.

## Temporary HomelabFS hold (since 2026-12-16)

Until the HomelabFS project is done, because its lab runs pin these files:

- standalone rocky: `kernel*`, `podman*` and `crun*` are not updated; every
  other package is.
- f3: no package updates at all, and no service restarts after them.

Both scripts log one `HomelabFS hold` line a day. The held packages get no
security fixes meanwhile. To end it, remove the marked blocks (and the test's
hold lines), deploy, and delete this section. The reminder is in the homelabfs
`ask` project, tag `updatehold`.

## Rocky pi2/pi3, r0/r1/r2 and standalone rocky

systemd `unattended-upgrade-rocky.timer`: `OnBootSec=10min`, hourly
`OnCalendar` at pi2 `:05`, pi3 `:35`, r0 `:05`, r1 `:25`, r2 `:45`, rocky `:55`,
`Persistent=true`. The oneshot service runs `daily`:

1. Stamp `/var/lib/unattended-upgrade/last-daily` is today: skip to the
   reboot check.
2. Partner gate (ping): pi2 needs pi3 (10.20.0.128), pi3 needs pi2
   (.127), each r-node needs both others. Miss: no stamp, retry next hour.
   Standalone rocky has no redundant partner and explicitly bypasses this
   package-update gate; it never automatically reboots.
3. Pis only: wait until the clock was NTP-synced this boot (no RTC); logs
   `WARNING: unattended-upgrade skipped: clock not NTP-synchronised` once.
4. `dnf -y upgrade` (`--disablerepo=f3s-dtail` when the repo is down),
   `needs-restarting -s` restarts, except units deferred to the next reboot:
   `dbus-broker`/`dbus`, `systemd-logind`, `systemd-*`, `user@`/`getty@`,
   `auditd` (logged as `not restarting <unit> live`; a live dbus-broker
   restart on 2026-12-11 left logind off the bus and SSH logins on rocky
   took ~2 min). Stamp only on success. On the Pis dnf leaves out
   `kernel-rpi*` and `raspberrypi2*`: see "Pi boot files" below.
5. Reboot check every tick, at most one reboot a day (`last-reboot`), partners
   up, r-nodes only on their weekday (`date +%u % 3`: r0 Mon/Thu/Sun, r1
   Tue/Fri, r2 Wed/Sat). Reboots when `needs-restarting -r` lists a package
   installed after `btime` from `/proc/stat` (its own boot time is wrong on
   the RTC-less Pis), or on the Pis when the newest `raspberrypi2-kernel4`
   differs from `uname -r` (once per target; a kernel that still isn't
   running after its reboot logs a daily WARNING instead). A Pi with a boot
   file missing never reboots and logs a daily WARNING.

Pi boot files: on 2026-12-21 `kernel-rpi-firmware` replaced
`raspberrypi2-firmware` on pi2. It installs into `/boot/efi`; the Pi's boot
ROM reads the top of `/boot`, where the old package's removal had deleted
`bootcode.bin`, `start.elf` and `fixup.dat`. pi2 did not come back from its
reboot on 2026-12-24. So Pi firmware and kernel updates are manual: update,
check that `bootcode.bin`, `start.elf`, `fixup.dat` and `kernel8.img` are in
`/boot`, then reboot with somebody able to reach the SD card. They get no
security fixes until then. A Pi that has lost the files sends five
DHCPDISCOVERs (network boot; triggerfish `/var/log/daemon`) and goes silent;
repair: copy the files of `raspberrypi2-firmware-6.1.31-v8.1.el9.altarch` to
the top of the card's first partition.

Logs: journal and the log file. Test harness:
`frontends/scripts/tests/unattended-upgrade-rocky.ksh`.

The standalone inventory/timer coverage and read-only k3s/kernel monitoring
are prepared in **jn3**, pending review and approved deployment; they are not
live merely because these instructions exist. See the
[upgrade maintenance policy](../../f3s/docs/upgrade-maintenance.md) for the
manual k3s cadence, f3 approval-only reboot policy and acceptance gates.

`rocky-kernel-audit` (pi2/pi3 only, timer 06:15 / 06:45;
`rocky_kernel_audit`): the SIG AltArch kernel has no Rocky errata, so the
running kernel's upstream version is checked against the OSV Linux feed.
State `/var/lib/rocky-kernel-audit`. OK / VULNERABLE (normal while no fixed
AltArch kernel exists, exit 0, baseline-diffed) / UNKNOWN (exit 3, fails the
unit). Upper bound for kernel-CNA CVEs only. Re-baseline: delete
`affected-cves`; accept a feed shrink: delete `baseline-cve-records`.

## FreeBSD f0-f3

Hourly root cron at f0 `:05`, f1 `:25`, f2 `:45`, f3 `:15`:

1. Stamp `/var/lib/unattended-upgrade/last-daily` is today: reboot check only.
2. `pkg upgrade -y`; when the custom repo is down,
   `pkg upgrade -y -r FreeBSD-ports -r FreeBSD-ports-kmods` (the 15.x repo
   names). Not partner-gated.
3. Restart sshd node_exporter dserver wireguard uptimed (never `vm` or
   networking). Stamp on success; a failure retries next hour.
4. Reboot check: f0-f2 only, with all sibling f-hosts pingable and (while
   this host's own k3s guest runs) the other two r-nodes' API servers
   answering, on their
   weekday (`date +%u % 3`: f0 2, f1 0, f2 1, offset from the r-nodes), at
   most once a day, after `vm stopall` has stopped every guest (else refuse),
   and with `reboot`, never `shutdown -r`. f3 never reboots (inventory
   `allow_reboot=false` and hardcoded).
5. The guests that ran before the reboot are listed in
   `/var/lib/unattended-upgrade/restart-guests`; the `resume` job (every 5
   minutes) starts them after the boot, because the k3s guests do not
   autostart. A refused reboot starts them again at once.

No `freebsd-update` automation; base patches are manual, but a pending kernel
still triggers the f0-f2 reboot. Roll out in the order f3, f1, f2, f0 (f0 is
the storage CARP master).

Planning and rollout records:
[`docs/archive/frontends/docs/`](../../docs/archive/frontends/docs/).
