# Gonf controller secrets

Recipes read secrets only with `api.MustSecret` / `api.OptionalSecret` and
the logical paths from `gonf/paths`. `cmd/gonf/main.go` sets the provider:

```go
api.SetSecretProvider(secret.NewSnapshot(secret.NewFallback(vault, secret.FileProvider{})))
```

`vault` is foostore (KeePass). References in its `foostore.Items` table come
from the vault; everything else comes from files below this directory.

| Logical path | Vault entry (Password field unless noted) | File fallback / legacy copy |
|---|---|---|
| `paths.GarageSecret("rpc_secret")` | `Infra/garage-rpc` | `gonf/secrets/garage/rpc_secret` |
| `garage.MetricsTokenSecret()` (`garage/metrics_token`) | `Infra/garage-metrics` | none; enrolled out of Git on 2026-10-24 (cn3) |
| `paths.FrontendSecret("etc/goprecords/<host>.token")`, blowfish and fishfinger | `Infra/goprecords-token-<host>` | `gonf/secrets/frontends/etc/goprecords/<host>.token` |
| `paths.FHostSecret("goprecords/<host>.token")` (`freebsd.GoprecordsToken`), f0-f3 | `Infra/goprecords-token-<host>` | none (imported from the hosts' `/etc/goprecords-upload.token`, task lk2) |
| `paths.PiSecret("goprecords/<host>.token")` (`goprecords.PiToken`), pi0-pi3 | (none yet) | `gonf/secrets/pis/goprecords/<host>.token` |
| `paths.PiAuxSecret("<host>", "{address,sshd.conf,pihole.env,guard.nft}")` (`rocky.AuxSecret`), Rocky Pis marked `StatusHost.Aux` | (none) | `gonf/secrets/pis/<host>/aux/*`; required for a marked host, so a controller without them fails instead of deploying the defaults |
| `paths.PiAuxSecret("<host>", ...)` (`rocky/auxservice.go`: `rocky_aux_{account,receiver,service,selftest,checks}`), Rocky Pis marked `StatusHost.Aux` | (none) | `gonf/secrets/pis/<host>/aux/`: `build/{Dockerfile,requirements.txt,aux_webhook.py}`, `image.env`, `aux.conf`, `aux.service`, `aux.logrotate`, `firewalld.rules` (one rich rule per line, as `--list-rich-rules` prints it), `reader/{aux-reader.cgi,httpd.conf,aux-reader-httpd.service,config.json,token.env,marker}`, `selftest/{aux-selftest,aux-selftest.service,aux-selftest.timer}`, `local.json`. Required for a marked host. The token and marker were generated on the host and copied here (ts4); to rotate them, change `reader/token.env`, `reader/marker` and `reader/config.json` together and push (the service restarts on the token). The reviewed copies and the runbook are in the private IQ notes. Optional `leak-words` (one word per line) feeds `etchosts/check-offline.py` |
| `paths.PiAuxSecret("<host>", "{address,name}")` (etchosts `aux.go`), inventory hosts marked `aux` | (none) | `gonf/secrets/pis/<host>/aux/{address,name}`; `name` is one `<label>.lan.buetow.org`. Required: every lab-view hosts file, the Pi-hole records and `triggerfish_local_names` read them |
| `paths.TriggerfishSecret("aux/forward")` (`triggerfish.ParseAuxForward`, read by `triggerfish_profiles_candidates`) | (none) | `gonf/secrets/triggerfish/aux/forward`: the lab-final aux forward (lab target, TCP/UDP ports, optional host address per segment; ROLLBACK.md ss4). Required: without it the router candidates are not staged |
| `paths.FHostSecret("carp/vhid1.pass")` (`freebsd.CarpPassSecret`), f0/f1 | `Infra/carp-vhid1-pass` | none (imported from the hosts' `ifconfig_re0_alias0` in `/etc/rc.conf`, task gk2; rotated 2026-09-25, task 1l2) |
| `paths.FrontendSecret("etc/rsync/shuriken.password")` | `Infra/rsync-shuriken` | none; task 9n3 preparation, provision only during an approved rollout |
| `paths.FrontendSecret("etc/foostats/ip-hmac.key")` | `Infra/foostats-ip-hmac` | none; task an3 preparation, provision only during an approved rollout |
| `paths.FrontendSecret("gogios/allowed-sources")` (`frontends.gogiosAllowedSourcesSecret`, read by `frontends_relayd`) | (none) | `gonf/secrets/frontends/gogios/allowed-sources`: the home's public egress addresses, one IPv4/IPv6 address or prefix per line, `#` comments (task or4). relayd passes the Gogios report names only from them. Required. When the home address changes, edit it and apply `frontends_relayd` |
| `paths.FrontendSecret("etc/check_syncthing/api.key")` | `Infra/syncthing-api-key` | `gonf/secrets/frontends/etc/check_syncthing/api.key`, the `<apikey>` from Syncthing's `config.xml` (task 504); migrated to the vault the same day |
| `paths.PiSecret("motioneye/{relay_secret,client_secret,admin.argon2,viewer.argon2}")` (`motioneye_compose`) | `Infra/motioneye-pi2-{relay-secret,client-secret,admin-argon2,viewer-argon2}` | none; values motionEye generated itself on pi2 (2026-12-15) |
| `paths.PiSecret("motioneye/incam0.password")` (`motioneye_compose`), `paths.CameraSecret("incam0/motioneye")` (`camera_incam0_config`) | `Infra/incam0-motioneye` | none; the camera's guest user motioneye |
| `paths.CameraSecret("incam0/admin")` (`camera_incam0_config`) | `Infra/incam0-admin` | none |
| `paths.PiSecret("motioneye/s3.access_key_id")` and `paths.PiSecret("motioneye/s3.secret_access_key")` (`motioneye_upload`) | `Infra/motioneye-pi2-s3`, UserName and Password fields | none; `terraform output -raw access_key_id` / `secret_access_key` in `~/git/terraform/s3-org-buetow-motioneye` (IAM user org-buetow-motioneye-user: put/get/list, no delete) |

A frontend added later has no vault row and reads the file. Migrating another
secret is one more table row; recipes keep the same logical path.

WireGuard keys and configs are not kept here. wireguardmeshgenerator
(`~/git/wireguardmeshgenerator`) owns wg0 and, since task 284 (2026-11-14),
the triggerfish wg2 access VPN (`/etc/hostname.wg2`, the laptop's
`wg2.conf`). The former untracked copy
`gonf/secrets/triggerfish/hostname.wg2` was deleted after the generator
reproduced it byte for byte.

The rsync password is one nonempty line without surrounding whitespace (an
optional final newline is accepted). The approved provisioning step must copy
the same value into Kubernetes Secret `services/shuriken-rsync-auth`, key
`password`, outside Git. Gonf writes `shuriken:<password>` to root-only
`/etc/rsyncd.secrets` on each frontend. No production rsync credential was
created as part of the local preparation. See
[the coordinated rollout](../../frontends/docs/rsync-security.md).

Foostats needs the same random hex key on both frontends (at least 64 hex
characters). Gonf writes only root-private `/etc/foostats/ip-hmac.key`; the
key is outside `/var/db/foostats`, the peer-only counter export. The canonical
Foostats checkout must support the private format; the old in-repo script is
no longer a deployment fallback. Neither this key nor its production entry
has been created during local preparation.

Garage metrics use a dedicated token, shared only with the external Kubernetes
Secret `monitoring/garage-metrics` (`token` key). Gonf writes it into the private
Garage TOML; Prometheus reads its mounted file. The controller helper defaults
to read-only checking and refuses credential replacement. The dedicated vault
entry and external Secret were provisioned with approval on 2026-10-24; no
metrics fallback file was created. See the
[ordered cn3 rollout](../../f3s/garage/admin-metrics.md).

## Fallback rules

- Fallback to files happens only when the vault says "not found", i.e. the
  reference isn't in the table.
- For a mapped reference, any other vault failure (locked, corrupt, auth,
  `foostore` missing) fails the plan record. It never serves a stale file
  copy.
- The vault is only touched when a task resolves a secret; `-list` and
  secret-free tasks never run foostore.
- `OptionalSecret` skips a host only when its own file is absent below an
  existing `gonf/secrets`. For goprecords that means: no token, no uploader
  declared, existing `/etc/goprecords-upload.token` left alone (the "keep"
  policy, see `goprecords.Client` in `gonf/goprecords/client.go`, shared by
  `frontends_goprecords` and `freebsd_goprecords_upload`).

## Controller prerequisites (mapped secrets)

- `foostore` with `foostore read` on `PATH`.
- `~/.config/foostore.json` with `kdbx_pass_file` set explicitly (machine
  reads never use `~/.master.pass`) and `kdbx_path` if the store isn't at
  `~/Documents/Keepass/master.kdbx`.
- The pass file: regular file owned by the gonf user, mode 0600 or 0400.

Check one entry without printing it (0 means readable):

```sh
foostore read --backend keepass --exact --raw --non-interactive --field Password -- Infra/garage-rpc >/dev/null; echo $?
```

Details: gonf's
[`docs/design/secrets.md`](https://github.com/snonux/gonf/blob/main/docs/design/secrets.md)
("Operator prerequisites", "secret.NewFallback").

## Working directory

Run gonf through `./gonf.sh` (any cwd; it changes into `gonf/`) or
`cd gonf && go run ./cmd/gonf ...`. Never `go run ./gonf/cmd/gonf` from the
repo root: the secrets root resolves relative to the process cwd, and the
record fails with `secrets directory "secrets" not found in the working
directory`.

## Bootstrap a checkout

From the repo root; copies files without printing them. The rsync exclusion
skips `frontends/secrets/.git`, which is legacy metadata.

```sh
umask 077
install -d -m 700 gonf/secrets/frontends gonf/secrets/garage
rsync -a --exclude='.git/' frontends/secrets/ gonf/secrets/frontends/
install -m 600 f3s/garage/secrets/rpc_secret gonf/secrets/garage/rpc_secret
find gonf/secrets -type d -exec chmod 700 {} +
find gonf/secrets -type f ! -name .gitignore ! -name README.md -exec chmod 600 {} +
```

`gonf/secrets/.gitignore` ignores every payload. Keep the Rex-era roots
(`frontends/secrets`, `f3s/garage/secrets`) and the legacy copies of migrated
secrets: deleting them needs separate, explicit approval.

Never put secret values in task names, inventory values, plan fixtures, logs
or commits.

Triggerfish uses the required file-backed secret
`frontends/etc/goprecords/triggerfish.token` (0600, ignored by git), issued
for the `triggerfish` API identity. The `triggerfish_upload` task refuses to
record without it.
