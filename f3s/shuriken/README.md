# shuriken

Kubernetes CronJobs that build and publish the `irregular.ninja` and
`alt.irregular.ninja` photo albums with
[shuriken.sh](https://github.com/snonux/shuriken.sh). Namespace `services`,
ArgoCD app `shuriken` (`f3s/shuriken/helm-chart`).

| CronJob | When (Europe/Sofia) | What |
|---|---|---|
| `shuriken` | hourly (12:00 excluded, beets-art slot); marker-gated: a tick generates only when the last successful run is >= 72h ago | `shuriken --generate --config` for each `/configs/*.conf`, sequentially, `--image-jobs 1` (`SHURIKEN_IMAGE_JOBS`) |
| `shuriken-sync` | 10:30, 18:30 | rsync each changed `dist/` to fishfinger and blowfish |

The `shuriken` CronJob ticks hourly but keeps marker files on the PV:
`/data/shuriken.sh/.last-generate-run` is the **hour-quantized** epoch of
the last fully successful multi-site run — a tick aborts early unless
that run is >= 72h ago, a missing or malformed marker means "never ran"
and generates immediately, and quantizing to the gate-pass hour keeps
the run pinned to one stable hour (a completion-time stamp would drift
an hour later every run, because the run duration rounds up to the next
tick; within one DST season the hour is stable — each spring-forward
transition shifts it one local hour later, where it re-pins).
`/data/shuriken.sh/.last-generate-fail` is stamped before every attempt
and removed on success, so it also covers runs killed by the nightly
power-off or the 6h deadline; a surviving marker backs the next retry
off for 4h. This self-heals missed
schedules — the cluster is powered off at night, so a fixed daily slot
silently no-ops whenever the nodes are down at that hour, while the
hourly tick just catches the first hour the cluster is back up (12:00
is skipped so a run doesn't start on top of the daily beets-art sweep).

Both CronJobs allow one pod retry (`backoffLimit: 1`, deadline per pod)
so a pod killed by an f3s power-off is retried after boot instead of
leaving a failed Job, a Degraded ArgoCD app and a KubeJobFailed alert.
A clean generation failure still fails the Job at once (podFailurePolicy,
see `cronjob.yaml`). A failed Job (and its KubeJobFailed alert) stays
until three newer Jobs fail (`failedJobsHistoryLimit`); successful runs
do not prune it. Clear it with `kubectl delete job -n services <job>`.

## Image

```sh
# in ~/git/shuriken.sh first: just build   (bin/shuriken must be current)
cd ~/git/conf/f3s/shuriken
just build-push      # -> r0.lan.buetow.org:30001/shuriken:<TAG>, run on rocky
```

Both CronJobs use `registry.lan.buetow.org:30001/shuriken:0.14.3`
on Alpine 3.24.4. This release encodes photo filenames in links and image
URLs, including names with `#`, `?` and `%`. The manifest digest is
`sha256:91531162a87326c63dd4fa44da9342dab6f5f7079056153f141a831901a241c8`. The previous tag `0.14.2` remains available for rollback.

Tags are immutable. For a new release or a base package refresh, build
under a new tag and update `TAG` in `docker-image/Justfile`, the chart's
`appVersion` and both CronJob images together. The unit tests check they
agree. The image carries rsync and openssh-client, no jq.

## Storage

PV/PVC `shuriken-data-pv`/`shuriken-data-pvc`: hostPath
`/data/nfs/k3svolumes` at `/data` (RWX). The whole tree is mounted because
`incoming/<site>` are relative symlinks into `../../syncthing/...`. Writes
only go to `/data/shuriken.sh/<site>/dist`. Sentinel:
`shuriken.sh/.nfs-sentinel`.

```
/data/nfs/k3svolumes/shuriken.sh/
  .nfs-sentinel
  .last-generate-run    # hour-quantized epoch of last successful generate (72h gate)
  .last-generate-fail   # epoch of last attempt, removed on success (4h retry backoff)
  .lock                 # flock shared with shuriken-sync (fd form, see cronjob.yaml)
  incoming/irregular.ninja      -> ../../syncthing/.../irregular.ninja
  incoming/alt.irregular.ninja  -> ../../syncthing/.../alt.irregular.ninja
  irregular.ninja/dist/
  alt.irregular.ninja/dist/
```

(The markers are written atomically via a same-directory `.<name>.tmp` +
rename; a leftover `.tmp` after a crash is harmless and overwritten by the
next run.)

Per-site `shuriken.conf` in `helm-chart/templates/configmap.yaml`, mounted at
`/configs`: `INCOMING_DIR` = the resolved syncthing path, `DIST_DIR` =
`/data/shuriken.sh/<site>/dist` (a real subdirectory, so the atomic-swap
rename works). No `SYNC_*` settings.

## Publishing

Task 9n3 deployed authenticated rsync daemon publishing over WireGuard on
2026-10-23. Each connection uses daemon user `shuriken`
and `--password-file=/etc/shuriken-rsync/password`. Separately provisioned
Kubernetes Secret `services/shuriken-rsync-auth`, key `password`, is mounted
read-only with mode 0400. No password is stored in Helm values, command-line
arguments, environment variables or Git.

The frontend modules `irregular-ninja` and `alt-irregular-ninja` in
`gonf/frontends/assets/rsyncd.conf.tmpl` require authentication, are hidden
from module listings, and allow numeric r-node/frontend WG addresses and
loopback only. They continue running as `uid=www`. The anonymous read-only
Joern module is separate. Existing system SSH authentication is unchanged.
Coordinate both sides using [the rollout guide](../../frontends/docs/rsync-security.md);
publishing the CronJob before its Secret and server credentials exist will
break publishing. The named vault entry and Kubernetes Secret are provisioned;
a bounded live Job successfully published both albums to both frontends.

A site is published when its complete `dist/status.json` differs from
`<site>/.last-published-status.json` on NFS. This includes `generated_at`,
so every successful regeneration publishes the reshuffled album even when
`image_count` and `total_size_bytes` are unchanged. Sync ticks without a
new generation skip publishing. The snapshot is replaced atomically only
after both mirrors succeed, so a failed publish is retried next tick.

The existing album trees are already owned by `www:www` on both frontends.
Do not repeat an unconditional recursive ownership change. The separate
Joern mirror migration changed ownership on fishfinger only and now runs as
`_joernsync` from its own cron. See the guide's dated live acceptance, including
the failed-second-mirror marker test and source-matching public status files.

Manual SSH publishing (`shuriken --sync`) still works from the image.

## Operate

```sh
just status          # CronJobs, PVC, ArgoCD
just run             # manual generate run, tails logs
just sync | argocd-status
```

`just run` goes through the same marker gate as the hourly ticks: if the
last successful run is < 72h ago (or the last attempt failed < 4h ago),
the manual run skips too. To force a regeneration, delete the markers
first (root on any r-node):
`rm /data/nfs/k3svolumes/shuriken.sh/.last-generate-{run,fail}`.


## Checks

Render/lint the chart and exercise its embedded scripts without a cluster
(requires Helm and Python with PyYAML):

```sh
helm lint f3s/shuriken/helm-chart
PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s f3s/shuriken/tests -v
```
