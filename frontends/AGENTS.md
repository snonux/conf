# Frontend infrastructure knowledge

OpenBSD frontends blowfish and fishfinger. Deployed with gonf from
`../gonf/frontends` (tasks `frontends_*`); this directory holds the assets.
Rex and its Perl `.tpl` templates are gone (git history only); the Go
renderers keep the same rules.

## Request flow

```
Internet -> relayd :443 -> routing decision -> httpd :8080 (<localhost>) or f3s k3s Traefik NodePort :31637 (<f3s>, 192.168.2.120-122)
```

- relayd terminates TLS on 443 (IPv4 and IPv6) and routes on the Host header.
  No explicit match falls through to the default backends: f3s first, then
  localhost.
- httpd listens on 8080 (behind relayd) and on 80 for ACME challenges and
  HTTP->HTTPS redirects, with a dedicated block for each server's own FQDN.
- Routing is explicit: an httpd server block alone does not make relayd send
  traffic there.

## gonf model

- `data.go`: topology lists `acmeHosts`, `f3sHosts`, `garageBuckets`,
  `prefixes` (`''`, `www.`, `standby.`) and the per-site policy
  (`Site`/`SiteFor`: single-family ipv4./ipv6. names via `Site.Family`,
  frontend FQDNs via `Site.FrontendHost`, f3s sites, dedicated TLS ports,
  expected HTTPS statuses, relayd upstreams). `TemplateData` appends the f3s
  hosts and Garage bucket names to the ACME hosts.
- `web.go`, `maildns.go`, `monitoring.go`, `acme.go` render httpd, relayd,
  NSD, Gogios and ACME per frontend on the controller (`EachHost` over the
  inventory `Server` values, `WithData` in `gonf/cluster`).
- `acmeHosts` get ACME certs, port-80 challenge blocks and explicit relayd
  routes to `<localhost>`. A host not in it falls through to f3s.
- `f3sHosts` get httpd's cluster-down fallback page (rewrite to
  `/index.html`) and relayd routes to the f3s backends; they're excluded from
  the `<localhost>` routes.

## Server FQDNs vs shared hosts

Shared service domains (foo.zone, irregular.ninja, f3s.buetow.org): same on
both servers, both hold the certs, expanded with all prefixes.

Server FQDNs (blowfish.buetow.org, fishfinger.buetow.org): each server has
only its own cert and there are no www./standby. records. They stay in
`acmeHosts` for routing, but:

1. ACME/port-80 loop: skip the current server's FQDN; it has its dedicated
   block. Otherwise httpd fails with "server defined twice".
2. relayd `tls keypair` loop: skip both server FQDNs and load
   `tls keypair <hostname>.<domain>` once. Otherwise relayd fails on the
   missing partner cert.
3. Gogios checks: server FQDNs get bare-hostname checks only, never prefix
   variants (those would be 12 false CRITICALs from DNS failures).

## Unattended updates and package audit

Deployed by `frontends_script` and `frontends_cron`. The `audit` mode is a
native `pkg_add -Iun` audit using signed `quirks` metadata plus the official
and fleet repos, not a CVE scanner. Clean runs are only logged; findings and
failures mail root and exit non-zero. Never let the audit fall back to
official packages alone: that would silently omit the fleet packages.
An unavailable fleet repo is expected: log `package audit SKIPPED` quietly
and defer the full audit without mail. Package-update fallback notices are
also log-only; other package changes and failures still produce cron mail.
Reference: `docs/unattended-upgrades.md`.

## Mail and authoritative DNS

`frontends_smtpd`, `frontends_nsd`, `frontends_dns_failover`. Both daemons
stage controller-rendered candidates and validate before touching live files:
`smtpd -n -f`; `nsd-checkzone` per zone then `nsd-checkconf`. Restart fan-in
is deliberate: aliases only run `newaliases`; smtpd restarts for config or
tables; nsd for key, config, zones or flags.

DNS HA (KISS design, restored 2026-11-13; foo.zone post "KISS high
availability with OpenBSD"): both frontends are independent NSD masters for
every zone, with no NOTIFY or zone transfer. Each runs `dns-publish.ksh`
(gonf `frontends_nsd`) and the every-minute `dns-failover.ksh` cron. The
preferred role alternates weekly by UTC week number (`date -u +%U`, Sunday
00:00 UTC; odd: fishfinger, even: blowfish, flipped 2026-12-04 in task 9s4 to
swap roles early), so each frontend serves the apex/www names every other
week and its daily `acme.sh` renews their certificates. If the preferred host
fails its `https://<host>.buetow.org/index.txt` check over IPv4 or IPv6 (3 tries, 6 s
apart, so one failed 10 s relayd check round cannot fail all three) and the
other is healthy, both frontends publish the other role; failover
and failback each took about 1 minute in the 2026-11-13 test, plus up to 300
s record TTL. A partition can make both promote themselves; that is
accepted. SOA serials and MNAMEs differ between the two masters by design
(each names itself). There is no TSIG key (removed 2026-11-13). The
2026-09-20 single-publisher design (blowfish publisher, fishfinger AXFR
secondary, no rotation) could not fail over when blowfish was down and let
fishfinger's apex certificates expire.

Cron jobs adopt an identical unmarked crontab line (same schedule and exact
command, no `NAME=value` line after it): it is replaced by the gonf block.
Any other difference means it isn't adopted and runs next to the gonf job,
so check `crontab -l` before changing a command or schedule; for a
different old line add `WithLegacyCommand(old)`. No raw crontab surgery in
scripts.

rc flags: `Service(name, WithFlags(""))` (httpd, relayd, inetd) and
`WithFlags(...)` (node_exporter) set them through `rcctl set`. nsd keeps its
`nsd_flags=` line in `/etc/rc.conf.local` (`nsdFlags`): its rc.d script has
default flags, so empty flags would never converge. `pkg_scripts` is a
plain line too (`rcConfLocalLine`).

## Deploy and test

```sh
./gonf.sh cluster frontends frontends_httpd frontends_relayd
```

Certificates are requested only by the Operational `frontends_acme_invoke`
(and the daily cron). A full run walks about 70 certificates and can outlast
gonf's default 5-minute command timeout, so pass a longer one before the
subcommand: `./gonf.sh -cmd-timeout 30m cluster frontends frontends_acme_invoke`.

Plans are rendered per host, pushed to both in parallel, validate
`/etc/httpd.conf` and `/etc/relayd.conf` before a live write, and restart
only after a changed, validated config.

```sh
ssh -p 2 rex@<server> "doas httpd -n; doas relayd -n; doas smtpd -n"
ssh -p 2 rex@<server> "doas nsd-checkconf /var/nsd/etc/nsd.conf"
ssh -p 2 rex@<server> "doas nsd-checkzone <zone> /var/nsd/zones/master/<zone>.zone"
ssh -p 2 rex@<server> "doas rcctl check httpd relayd smtpd nsd"
```

## Gogios

- User `_gogios`, config `/etc/gogios.json` (`renderGogios` in
  `../gonf/frontends/monitoring.go`), output
  `/var/www/htdocs/gogios/index.html` and `index.json` (until task or4 in
  `self/gogios`, which every frontend FQDN listed publicly; httpd now answers
  `/gogios*` there with 403), state
  `/var/db/gogios/` (private; it must survive reboots, and `/etc/rc` empties
  `/var/run` at boot).
- The report is not public (task or4). Two ways in:
  - wg0: each frontend's httpd serves it on its wg0 addresses only, plain
    HTTP port 8080 (`http://<host>.wg0.wan.buetow.org:8080/`). The peer's
    Gogios (`PeerURL`) and f3sctl on pi0/pi1 (`gogios_url` in
    `../gonf/netbsd/assets/controller.json`) read `index.json` there.
  - `https://gogios.buetow.org/` (and www./standby.): relayd passes these
    names only `from` the home's public egress addresses, kept in the
    git-ignored gonf secret `frontends/gogios/allowed-sources`
    (`../gonf/frontends/gogios_access.go`). Every other client gets relayd's
    `HTTP/1.0 403`, which the site and peer-certificate checks expect. When
    the home address changes, edit the secret and apply `frontends_relayd`.
- Cron every 5 minutes, around the clock. `RunInterval` per check is independent:
  a 3600 s TLS check only reruns when its interval expired.

## Raspberry Pi roles (for monitoring)

- pi0/pi1: NetBSD 11.0, static HTTP on 80 with base-system bozohttpd. Check
  `http://pi0.lan.buetow.org` and `http://pi1.lan.buetow.org`. Validate NPF
  and its TCP 22/80/2222 rules.
- pi2/pi3: Pi-hole DNS on 53 and admin UI on 80. Check DNS against both and
  the admin UI. `firewall-cmd --state` guidance applies to these Rocky hosts
  only.
- relayd can't rewrite paths, so bozohttpd uses directory vhosts under
  `/var/www/html` (config in `/etc/rc.d/bozohttpd`, `/etc/rc.conf`):
  `f3s.buetow.org` (www., standby. are symlinks) and `snonux.foo`
  (www. symlink). relayd passes Host through unchanged.

## relayd file descriptors (manual, not gonf)

relayd loads 67+ keypairs. With the default daemon class limit of 1024 open
files SNI silently fails and relayd serves the first cert (`foo.zone`). The
daemon class in `/etc/login.conf` on both frontends is therefore:

```
daemon:\
        :ignorenologin:\
        :datasize=4096M:\
        :maxproc=infinity:\
        :openfiles-max=4096:\
        :openfiles-cur=4096:\
        :stacksize-cur=8M:\
        :tc=default:
```

This is a manual edit, not managed by gonf. Re-apply after an OpenBSD upgrade
replaces `/etc/login.conf`, then:

```sh
doas rm /etc/login.conf.db && doas cap_mkdb /etc/login.conf && doas rcctl restart relayd
doas su -c daemon -s /bin/sh root -c "ulimit -n"    # 4096
```

Do not check with `relayd -dvv | grep socket_rlimit`: that starts a second,
foreground relayd next to the running one and keeps it alive after grep
exits (it happened on blowfish on 2026-09-26 and had to be killed).

Never ship `/etc/login.conf.d/daemon`: OpenBSD uses a fragment instead of
the whole class, so relayd would lose `ignorenologin`, `datasize`, `maxproc`
and `stacksize-cur`. `frontends_relayd` removes `/etc/login.conf.d/daemon` and
any `daemon.db` (`NoLoginClass("daemon")`) and restarts relayd once if it
removed something. The `inetd` fragment stays; its `tc=daemon` resolves
against `/etc/login.conf`.

## blowfish disk layout (manual, not gonf)

blowfish's `/var` is only 3.5G, and the irregular.ninja photo site outgrew it
(74% on 2026-09-25). The empty `/usr/obj` partition (`sd0j`, 5.8G; nothing
builds from source here) is now mounted at `/var/www/htdocs/irregular.ninja`:
fstab line `31bfd9d9a6788844.j /var/www/htdocs/irregular.ninja ffs
rw,nodev,nosuid,noexec 1 2`, placed after the `/var` line so `/var` mounts
first. Backup of the old fstab: `/etc/fstab.bak-20260925`. fishfinger has a
5G `/var` and keeps the stock layout. A reinstall of blowfish must recreate
this mount before restoring the site.

## OpenBSD release upgrades (sysupgrade)

`sysupgrade` fails if `/var/www` is a symlink. It used to point to
`/home/var/www` for disk-space reasons (see the foo.zone post "One reason why I
love OpenBSD", note to myself): undo such a symlink before the upgrade and
restore it afterwards. As of 2026-09-25 `/var/www` is a real directory on both
gateways; fishfinger still has the old link parked as `/var/www.DELETEME`.
blowfish's `sd0j` mount inside it (`/var/www/htdocs/irregular.ninja`, see the
disk-layout section above) can stay mounted: the upgrade kernel mounts the
fstab filesystems in order and the base sets never touch that path (7.9
upgrade, 2026-09-26). Check `/`, `/usr` (>= 1.1G) and `/home` (the sets land
in `/home/_sysupgrade`) free space first.

Procedure (one gateway at a time, the inactive one first: the active role is
`role=` in `/var/nsd/gonf-publisher/state`; rebooting the active one fails DNS
over to the other within about a minute, see DNS HA above):

1. Back up `/etc`, `/var/nsd/{etc,zones}`, `/var/www/conf` to
   `/home/pre<rel>-backup` (0700: `etc.tgz` holds secrets).
2. `doas sysupgrade -n`, then `doas shutdown -r now`; SSH is back after
   5-7 minutes.
3. `doas syspatch` until `syspatch -c` is empty, reboot for a kernel patch.
4. `doas pkg_add -u`. `PKG_PATH` must be unset or start with `installpath`
   (root's and rex's managed `.profile` use `installpath:<fleet repo>`): a
   custom-only value replaces `/etc/installurl`.
5. `doas sysmerge -b`, `doas fw_update`; re-apply the relayd openfiles limit
   if `login.conf` was replaced.
6. Build the fleet packages into a new `openbsd/<rel>/` pkgrepo tree
   (`packages/Makefile` `OPENBSD_VERSION`, build VM on the new release),
   bump `customOpenBSDPackages` in `../gonf/frontends/monitoring.go` and
   apply `frontends_pkg_repo`. The unattended-upgrade audit builds the fleet
   URL from `uname -r`, so it misses the fleet packages until that tree
   exists. Reinstall the same versions from the new tree with `pkg_add -u
   -D installed dtail gogios`, then `rcctl restart dserver` (host key in
   `/var/db/dserver` survives). Both packages carry `pkgpath=local/<name>`
   (dtail since 2026-09-26, task 7l2), so pkg_add -u matches them.
7. Verify services, `relayd -n`/`httpd -n`/`nsd-checkconf`, the same role
   and apex records on both nameservers, wg handshakes, a gonf dry-run of the
   frontends aggregate, and a green Gogios run.

7.9 -> 8.0 (2026-11-13): fishfinger, then blowfish, 19 syspatches each;
`sysmerge -b` left login.conf, mail/aliases, sshd_config, nsd.conf (all kept
local) and cert.pem (stock installed, no local CA). dtail and gogios still
run the 7.9 builds; no `openbsd/8.0/` tree yet. Details in IQ
(`topics/infra/f3s/network/frontends-openbsd-upgrade.md`).

7.8 -> 7.9 (2026-09-26): both gateways upgraded (fishfinger 08:49-09:16,
blowfish 10:13-10:21 CEST), 21 syspatches each; `sysmerge -b` touched only
cert.pem and X11 files, `login.conf` unchanged on both. `/var/gemini` and
`/var/www.DELETEME` (symlinks into /home on fishfinger) are not base-set
paths and did not disturb sysupgrade. dtail-4.3.2-ng (rebuilt from the same
dtail commit as the 7.8 package, e76e0e6) and gogios-1.7.1 were rebuilt into
`openbsd/7.9/` and both gateways reinstalled from it; the `openbsd/7.8/`
tree was deleted on 2026-09-26, together with `/home/pre79-backup` on both
gateways and the 7.8 build-VM disk.

Expect Gogios HTTPS criticals for a check run that lands in the first
minutes after boot: on 2026-09-26 the first cron run after fishfinger's
reboot (09:20) loaded the 1G host, relayd's `check http "/"` on
`<localhost>` failed briefly (09:20:50-59), and requests routed there ended
as "session failed" (znc.buetow.org HTTPS IPv4/IPv6 "No data received").
After blowfish's reboot the 10:26 run had every HTTPS IPv6 check critical
(the AAAA records point at blowfish). The HTTPS checks rerun every 300 s and
cleared on their own; the hourly TLS checks keep a failure up to an hour.

The same happened in normal operation on fishfinger (one vCPU) until task
8s4 (2026-12-03): about 16 times a day, mostly in the first seconds of a
Gogios minute (every 5 min), one relayd check round missed its 200 ms budget
and every host of every table went down at once (loopback httpd and the LAN
TCP checks alike, while httpd answered loopback probes in under 70 ms).
`<localhost>` stayed down until the next round 10 s later, so every request
routed there was a 502 with no backend (`-> :0`), and dns-failover moved DNS
to blowfish and back a minute later. relayd.conf now has a global
`timeout 1000`, `retry 2` on the loopback tables (`<localhost>`,
`<f3s_static_proxy>`: they are the last fallback, so marking them down only
turns requests into 502s) and `log state changes`, which puts host up/down
transitions in `/var/log/daemon`. A 502 burst with `-> :0` for a route whose
table is down for a known reason (f3s off) is expected and not this problem;
check whether same-second requests to `<localhost>` still succeeded.
