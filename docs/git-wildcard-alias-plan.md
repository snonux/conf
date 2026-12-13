# REPO.git.buetow.org → git.buetow.org/REPO (wildcard alias)

## Context
`git.buetow.org/<name>` is served by the govanity CGI on both OpenBSD frontends
(blowfish, fishfinger): relayd terminates TLS → httpd :8080 → slowcgi →
`/var/www/cgi-bin/govanity` (302 to github.com/snonux/<name>, go-import page).
Wanted: any `REPO.git.buetow.org` (http and https) redirects to
`https://git.buetow.org/REPO<path>?<query>`, with no list of repos, a single
wildcard certificate `*.git.buetow.org`, a Gogios check of it, and all of it
managed by conf/gonf.

**How the certificate gets made (checked):** the frontends use OpenBSD
`acme-client`, which only does http-01. Let's Encrypt issues wildcards only over
DNS-01, so acme-client cannot make it. `lego-4.35.2` is in the OpenBSD 8.0
packages (`pkg_info -Q lego` on blowfish) and does DNS-01 with an `exec` hook.
The catch: both frontends are independent nsd masters for buetow.org (zone
transfer was retired on purpose, "KISS HA"), and Let's Encrypt asks either
nameserver, so the TXT record has to be served by **both**.

**Design (no zone transfer, no SSH, no private-key copying):** each frontend
issues its **own** wildcard certificate with lego. A small zone
`_acme-challenge.git.buetow.org`, delegated to both frontends, holds a
TXT file for each issuer. When lego calls the hook, the hook writes this
frontend's TXT file locally and also pushes it over wg0 to the peer through a
new rsync-daemon module (same `shuriken` auth as the existing push modules). A
cron job on each frontend rebuilds the challenge zone from both files every
minute and runs `nsd-control reload` when it changed. lego's propagation check
polls both authoritative nameservers until the TXT is there (timeout about 5 min).
The two certificates can both be valid at once. Whichever frontend is DNS
master holds its own current one, so failover keeps working.

## Changes (all in `gonf/frontends/` + zone template)

1. **DNS**: in `frontends/var/nsd/zones/master/buetow.org.zone.tpl`:
   - `*.git 300 IN A/AAAA @MASTER_IPV4@/@MASTER_IPV6@ ; Enable failover`
     (this follows failover the same way as the `git` lines). Names that
     already exist (`www.git`, `standby.git`) still win over the wildcard,
     so repos called "www" or "standby" can't use the alias. Accepted.
   - `_acme-challenge.git IN NS fishfinger.buetow.org.` + `blowfish.buetow.org.`
   - Add the new zone to the nsd.conf the publisher renders
     (`assets/nsd-master.conf.tmpl` gets its zone list from `maildns.go`): name
     `_acme-challenge.git.buetow.org`, zonefile
     `/var/nsd/zones/acme-challenge/zone`. The cron script owns the file, not
     dns-publish.ksh, so the buetow.org serial/publisher logic is untouched.
     The publisher must not prune it.

2. **New file `gonf/frontends/gitalias.go`** (functions ≤30 lines, doc comments
   explaining the reasons):
   - `Packages("lego")`; dirs `/etc/lego` (RootPrivate),
     `/var/nsd/zones/acme-challenge` (+ `incoming/`, writable by the rsync module uid).
   - `/usr/local/libexec/acme-dns-hook` (asset `acme-dns-hook.sh`, RootExec):
     `present|cleanup <fqdn> <value>` → write/remove
     `acme-challenge/<self>.txt`, rebuild the zone locally, and
     `rsync --password-file /etc/acme/rsync.password` the file to
     `rsync://shuriken@<peer wg0 IPv4>/acme-challenge/<self>.txt`. The peer
     address comes from `wireGuardAddressFor`. On cleanup it pushes an empty file.
   - `/usr/local/libexec/acme-challenge-zone` (asset): builds the zone from a fixed
     SOA/NS header (serial = epoch) plus the local and incoming `*.txt` files,
     and runs `nsd-control reload _acme-challenge.git.buetow.org` only when the
     content changed. `CronAt("frontend-acme-challenge-zone", "* * * * *", …)`.
   - `/etc/acme/rsync.password` (RootPrivate, WithSensitive), taken from the same
     `paths.FrontendSecret("etc/rsync/shuriken.password")` that `rsync.go` uses.
   - `/usr/local/bin/acme-wildcard.sh` (asset): runs
     `lego --path /etc/lego --dns exec --domains '*.git.buetow.org'
     --email hostmaster@buetow.org --accept-tos` with `run` when there is no
     certificate yet, `renew --days 30` otherwise (`EXEC_PATH`=hook,
     `EXEC_PROPAGATION_TIMEOUT=300`). It copies
     `_.git.buetow.org.crt/.key` to `/etc/ssl/wildcard.git.buetow.org.fullchain.pem`
     / `/etc/ssl/private/wildcard.git.buetow.org.key` (+ `.crt` symlink) and
     exits 3 when the bytes changed. Before the first issue, it puts in the
     foo.zone placeholder the way `ensure_placeholder_cert` does, so relayd
     can always load the keypair.
   - Hook it into `assets/acme.sh.tmpl` after the CERTIFICATES loop: changed →
     `reload_relayd=yes`, failure → `failed=yes`. That gives the existing
     daily run, `frontends_acme_invoke` and the failure mail.
   - Register the task as a method on the struct that owns `ACME` (doc comment →
     `go generate ./...` for `desc_gen.go`), with
     `Needs(Maintenance.ACME, MailDNS.NSD)` and not Operational, so it joins the
     `frontends` aggregate.

3. **rsync module** (`assets/rsyncd.conf.tmpl`, `rsync.go`): `[acme-challenge]`,
   path `/var/nsd/zones/acme-challenge/incoming`, read only = no,
   `hosts allow` = only the blowfish/fishfinger wg0 addresses (a new
   `FrontendPeers` field), with shuriken auth.

4. **httpd** (`assets/httpd.conf.tmpl`, `web.go` template data):
   - port 80: `server "*.git.buetow.org"` → `block return 302
     "https://$HTTP_HOST$REQUEST_URI"`.
   - 8080: `server "*.git.buetow.org"`, placed **after** the GoVanityHosts
     block (httpd uses the first matching server, so `www.git`/`standby.git`
     keep their own blocks). Every path goes to the govanity fastcgi.

5. **govanity CGI** (`assets/govanity.cgi`, header comment updated): when
   `$HTTP_HOST` (lowercased, port removed) is `<name>.git.buetow.org`, check
   `<name>` with the existing name rule and
   `302 https://git.buetow.org/<name>$REQUEST_URI` (`/` → no trailing slash).
   It goes through git.buetow.org so the forge mapping stays in one place.

6. **relayd** (`assets/relayd.conf.tmpl`, `web.go`): `tls keypair
   wildcard.git.buetow.org` in `http protocol "https"`, plus
   `pass request header "Host" value "*.git.buetow.org" forward to <localhost>`.
   libtls picks the keypair by SNI and does match wildcard SANs.
   relayd.conf(5) header values take globs; confirm with `relayd -n`.

7. **Gogios** (`peer_certificates.go`, or a sibling in `monitoring.go`): one
   check per frontend and address family, `Local: true`:
   `check_curl -S -D --sni -H gonf.git.buetow.org -I <own addr> -C 20,7
   --continue-after-certificate -e "HTTP/1.1 302"`. This tests each frontend's
   own wildcard certificate (the inactive one too) for hostname match, trust
   and expiry. Optionally also check the Location header.

8. **Docs**: update the IQ f3s frontend/TLS topic with the lego/DNS-01 flow,
   the challenge zone, and the pitfall that a stale relayd needs a restart.

## Verification
- `cd gonf && go build ./... && go vet ./... && go generate ./...` (no diff left over).
- `./gonf.sh -list` shows the new task. Dry run/plan, then
  `./gonf.sh cluster frontends frontends`.
- On each frontend: `relayd -n`, `httpd -n`, `nsd-checkconf`, `rcctl check
  relayd httpd nsd slowcgi`.
- `dig @blowfish.buetow.org` and `@fishfinger.buetow.org`
  `foo.git.buetow.org A` and `_acme-challenge.git.buetow.org SOA`.
- Issue on blowfish first (`acme-wildcard.sh` by hand; try
  `--server` staging first), watch the TXT appear on both NS, then fishfinger.
- `openssl s_client -connect <each frontend>:443 -servername gonf.git.buetow.org`
  → SAN `*.git.buetow.org`, Let's Encrypt issuer.
- `curl -sI https://gonf.git.buetow.org/tree/master?x=1` → 302 to
  `https://git.buetow.org/gonf/tree/master?x=1`. `curl -sI http://gonf.git.buetow.org/`
  → 302 to https. `git clone https://gonf.git.buetow.org` works (two redirects).
- The Gogios checks are green on both frontends.
- Commit and push in conf.
