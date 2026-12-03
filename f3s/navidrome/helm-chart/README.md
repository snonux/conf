# Navidrome

Subsonic-compatible music server, `deluan/navidrome:0.65.0` (pinned by
digest; the same index as upstream's new official `navidrome/navidrome`),
port 4533.
Namespace `services`, ArgoCD app `navidrome`, runs on any r-node (both
volumes are NFS hostPath; shared music PVC with
[beets-art](../../beets-art/helm-chart/README.md)).

| Ingress | Path |
|---|---|
| `https://navidrome.f3s.buetow.org` | OpenBSD relayd, WireGuard, Let's Encrypt |
| `https://navidrome.f3s.lan.buetow.org` | CARP VIP 10.20.0.138, self-signed LAN CA ([LAN access](../../docs/lan-access-setup-guide.md)) |

| Volume | Size | Mount |
|---|---|---|
| `/data/nfs/k3svolumes/navidrome/data` (`navidrome-data-nfs-pvc`) | 10Gi | `/data` (SQLite DB) |
| `/data/nfs/k3svolumes/navidrome/music` (`navidrome-music-pvc`, RWX) | 200Gi | `/music` |
| node-local `emptyDir` | 1Gi | `/cache` (`ND_CACHEFOLDER`, image/transcode cache, disposable) |

Until 2026-09-25 `/data` was a local-path PVC on r1 with a `nodeSelector`;
it moved back to NFS so r1 is no longer a single point of failure, with the
cache kept node-local (the reason it had left NFS: ~19 s image-cache init).

Env in `templates/deployment.yaml`: `ND_LOGLEVEL=info`, `ND_BASEURL=""`,
`ND_CACHEFOLDER=/cache`, `ND_ENABLESHARING=false` (preserves the pre-0.63
sharing default), `ND_CONFIGFILE=/config/navidrome.toml` and
`ND_DEVEXTERNALSCANNER=false` (see [SQLite on NFS](#sqlite-on-nfs-unix-excl)).
The config file (`templates/configmap.yaml`) holds `DbPath` and the scan
schedule. Add music by copying it into the music dir on the NFS server. The
hourly periodic scan imports it within the hour (see
[Library scans](#library-scans)). Users are managed in the web UI (first
visit creates the admin).

```sh
just status | logs [lines] | port-forward [4533] | sync | argocd-status | restart
```

Clients: play:Sub, substreamer (iOS); DSub, Ultrasonic, substreamer
(Android); Sublime Music, Sonixd.

## Library scans

Navidrome finds new music in three ways:

- **Periodic scan**, hourly: `[Scanner] Schedule = "@every 1h"` in
  `navidrome.toml`. The interval counts from pod start. The startup log
  shows `Scheduling periodic scan schedule="@every 1h"`. A quick scan of
  the whole library takes 1-4 s over NFS, so the load is small.
- **Startup scan**: every pod start runs a quick scan
  (`Scanner.ScanOnStartup`, default on); it becomes a full scan after a
  DB migration, a changed PID config or an interrupted full scan.
- **Watcher**: inotify on `/music`. On an NFS client, inotify only reports
  changes made through that node's own mount. Files copied in on the NFS
  server (f0) or from another r-node do not trigger it. They wait for the
  next periodic scan.

Until 2026-11-09 the chart set `ND_SCANSCHEDULE=1h`. 0.63 and later ignore
that old key, so the log said "Periodic scan is DISABLED" and server-side
additions only appeared after a restart (task o44). The schedule now lives
in the config file because Navidrome warns about unknown keys there
(`Option '...' is not recognized`) but ignores unknown `ND_*` variables
silently. Accepted values (robfig/cron via `scheduler.ParseCrontab` in
0.64.2 and 0.65.0): a cron spec (`0 * * * *`), a descriptor (`@every 1h`) or a bare Go
duration (`1h` becomes `@every 1h`); `0` disables it.

Verified on 2026-11-09 with fixtures built from the rendered chart. A copied
DB with this config logged the `@every 1h` schedule. A fresh-DB fixture ran
the same config with `@every 2m`. An album copied in on f0 and one copied
in from r0 caused no watcher event; the next scheduled scan imported both.
An album copied in on the pod's own node triggered the watcher within 5 s.
Evidence: `~/.local/state/conf/o44-navidrome-20261109/`.

To see new music sooner than the next periodic scan, start a scan by hand
in one of these ways:

- Web UI as admin: the activity panel (top right), "Quick Scan".
- `just restart`: the startup scan picks it up.

The native `navidrome scan` CLI cannot run next to the server, because the
DB is exclusively locked.

## SQLite on NFS (unix-excl)

`templates/configmap.yaml` sets the database DSN in the config file:

```toml
DbPath = "file:/data/navidrome.db?vfs=unix-excl&_busy_timeout=15000&_journal_mode=WAL&_foreign_keys=on&synchronous=normal"
```

Why (task 444, 2026-11-08): the r-nodes mount the export over NFSv4.2
through stunnel (`local_lock=none`). With SQLite's default `unix` VFS every
transaction locks `navidrome.db` and its mmap'd WAL index
(`navidrome.db-shm`) through NFS LOCK/LOCKU calls, each flushing and
invalidating the client cache. A copy of the DB on r1 managed about 50 write
and 230 point-read transactions per second that way. 0.63.2 fits in that;
0.64.2's new artwork queue (about 2,800 albums and artists to resolve after
the upgrade) does not, so logins and album queries timed out. That was the
regression in the October trials. Threads hung in
`fcntl -> do_unlk -> nfs_iocounter_wait` on `navidrome.db-shm`.

`vfs=unix-excl` holds one exclusive POSIX lock for the life of the process
and keeps the WAL index in heap memory (no `-shm` file). The connections in
the pool keep normal WAL semantics. The same NFS copy then managed about
12,700 writes/s and 48,000 point reads/s.

Constraints that follow:

- `DbPath` must come from the config file. 0.64.2 and 0.65.0 have no viper
  default for `dbpath`, so `ND_DBPATH` is silently ignored. The private-cache retry in
  October never took effect for that reason.
- `file:` is not required for `vfs=`: go-sqlite3 v1.14.52 reads `vfs` from
  the query with or without the prefix. Only `cache=shared` needs `file:`.
  Upstream's default has no `file:`, so its `cache=shared` was never in force
  (connections were always private), and it is left out here. `file:` stays
  because this exact string passed the fixtures (one exclusive lock, no
  `-shm`). Dropping it needs that check repeated on a fixture.
- `synchronous=normal` has no effect (go-sqlite3's key is `_synchronous`). It
  is kept as tested; go-sqlite3 sets `synchronous = NORMAL` by default anyway.
- No second process can open the DB while Navidrome runs. The scanner runs
  in-process (`ND_DEVEXTERNALSCANNER=false`, a developer option). No native
  CLI command runs alongside the server. With the pod stopped, `user`,
  `pls`, `missing`, `plugin`, `artwork` and `scan` work. Under 0.64.2
  `backup`, `doctor` and `search` aborted with "No existing database"
  (`requireExistingDB` checked `file:/data/navidrome.db`); 0.65.0 resolves
  the path with `db.FilePath`, which strips `file:` and the query, so they
  should work too (not yet exercised here). An online `sqlite3`
  backup from another process also fails. Back up from a ZFS snapshot of
  `zdata/enc/nfsdata`, or copy the files with the pod stopped.
- A second pod (rollout overlap, node partition) fails with `database is
  locked` and restarts until the lock is free; `Recreate` avoids overlap.

Copied-DB fixture on the same NFS export, 0.64.2, this config, chart pod spec:
startup 4 s (1 min 26 s with the default DSN), login 0.06 s, wrong password
401, existing song, playlist, star, play queue and the first 64 KiB of the
stream unchanged, album list 0.27 s, and a 12-minute soak without errors.
With the default DSN the same copy timed out on login. Evidence:
`~/.local/state/conf/444-navidrome-20261108/`.

## Upgrade and rollback

### 0.65.0 (task cs4, 2026-12-03)

Backup first: Argo auto-sync paused (`automated.enabled: false` on the live
Application), Deployment scaled to 0, then the closed DB (fully
checkpointed, no `-wal`) copied to `/data/navidrome-before-0.65.0.db` and to
`~/.local/state/conf/cs4-20261203/` on the laptop (integrity ok, schema
20260922230428). Counts: 2,626 tracks, 901 albums, 1,879 artists, 1 user
(admin), 0 playlists, 297 annotations (5 stars, 411 plays), 1 play queue.

The schema migrations (to 20261127164354) add the player API-key column,
the per-library PID columns, `api_grant`, `folder.lyrics_files` and
`album.birth_time`, and set album `created_at` to the first scan time. They
keep album IDs: a library scanned with the old default PID gets it as a
per-library override, and nothing forces a full rescan.

Upstream's breaking changes, as they apply here:
- Last.fm leaves the default `Agents` (now `deezer,listenbrainz`). It never
  ran here: the agent needs `LastFM.ApiKey` and `LastFM.Secret`, and
  neither is set (no user had a Last.fm session either). `Agents` stays at
  the default; set it, and the key, only to bring Last.fm in.
- "Recently added" sorts by first scan time (`RecentlyAddedBy = "scan"`)
  instead of the oldest file birth time. Kept at the default.
- Movement number and count (ID3 `MVIN`, MP4) need a full scan. The library
  is FLAC except for 20 M4A and 1 MP3 files.
- `setRating` rejects values outside 0-5; no stored rating was out of range.

Rolled out on 2026-12-03 (conf push `2ea9a0e`, auto-sync re-enabled 21:08
UTC). Verified:
- Argo Synced/Healthy; pod Ready on digest `9e53a54a`, 0 restarts.
- Migration to 20261127164354 (the scan-time migration took 0.5 s),
  startup 3.05 s, no error lines.
- `/ping` 200; `/rest/ping` reports `serverVersion` 0.65.0 and rejects
  wrong credentials (code 40); a wrong web login gets 401; both ingress
  hosts answer with the UI.
- On r0, one exclusive POSIX lock on `navidrome.db` and no `-shm`: the
  unix-excl DSN still works with go-sqlite3 v1.14.53.
- DB counts after the migration and after the full scan equal the backup:
  tracks, albums, user, playlists, annotations, stars, plays, play queue;
  all 901 album IDs unchanged. The 631 tracks flagged missing (old `Tidal/`
  and `FLACs/` paths, 10 under `Metal/MASTER_BOOT_RECORD`) were already
  missing before; `Scanner.PurgeMissing` is `never`.

Full scan: done once with the server stopped (auto-sync paused, Deployment
at 0), as a one-off pod running `navidrome scan --full` with this chart's
image, config, PVCs and env (no node pinning). It took 31 s, refreshed 69
albums and filled `folder.lyrics_files` for all 360 folders, so lyrics
requests no longer probe every suffix. No file in the library has
movement tags. The scan split the participant credit "Atia Boggs p/k/a
Ink" at the slashes into three artists (1,879 to 1,881 artists); cosmetic.
Startup logs "Artwork: Config changed since the last full reprocess"
because `Agents` is one of its inputs; `navidrome artwork reprocess --all`
(with the server stopped) clears it, but nothing needs it. Receipts:
`~/.local/state/conf/cs4-20261203/`.

Rollback to 0.64.2: as below, with `navidrome-before-0.65.0.db` and the
0.64.2 image (`sha256:38dc2727...`). Writes made under 0.65.0 are lost.

### 0.64.2 (task 444, 2026-11-09)

0.64 migrates the schema (canonical IDs, artwork tables). Rolled out on
2026-11-09 (11:33 UTC, conf push `1fc3dfa`). A one-time `pre-upgrade-backup`
init container copied the closed 0.63.2 DB to
`/data/navidrome-before-0.64.2.db` and compared the copy before the first
0.64.2 start. It was removed once the rollout was verified; the backup file
stays (integrity ok, schema 20260703013908). The f0 snapshot
`zdata/enc/nfsdata@444-navidrome-before-0642-20261109` (hold
`444-navidrome-upgrade`) was taken just before. Release the hold once
rollback is no longer wanted, because holds block zrepl pruning.

Verified after the rollout:
- Argo Synced/Healthy; pod Ready on digest `38dc2727`, 0 restarts.
- `Loaded configuration file=/config/navidrome.toml`; migration to 20260922230428.
- Startup 3.8 s, no error lines.
- On the node, one exclusive POSIX lock on `navidrome.db` and no `-shm`.
- `/ping` 200; a wrong login was rejected with 401 in 0.04 s.
- Both ingress hosts answer.

0.64 changes song and playlist IDs to canonical ones. Library IDs, users,
passwords, stars, play counts and play queues are kept.

Rollback to 0.63.2:

1. Hold GitOps: set `automated.enabled: false` on the live Application
   (`kubectl -n cicd patch application navidrome --type merge -p
   '{"spec":{"syncPolicy":{"automated":{"enabled":false}}}}'`; it holds
   because the Application is applied with kubectl), then scale the
   Deployment to 0.
2. In `/data/nfs/k3svolumes/navidrome/data`: move `navidrome.db`, `-wal` and
   `-shm` aside, copy `navidrome-before-0.64.2.db` to `navidrome.db` (and its
   `-wal` if present).
3. Revert the chart commit (image, configmap, env) and push. Before
   re-enabling auto-sync, hard-refresh the app (`kubectl -n cicd annotate
   application navidrome argocd.argoproj.io/refresh=hard --overwrite`)
   and confirm `status.sync.revision` is the revert commit: a sync on a
   stale revision would start the newer image against the restored DB
   and migrate it again (cs4 review). Then re-enable auto-sync.

Writes made under 0.64.2 (plays, stars, playlists, users) are lost on
rollback. Never roll back the shared NFS dataset for this.

## Lyrics

Navidrome (0.64.2 and later) reads existing lyrics from sidecar files or embedded
metadata. Its default `LyricsPriority` is
`.ttml,.yaml,.yml,.elrc,.lrc,.srt,.txt,embedded`; the first available source wins.
For `Artist/Album/Song.mp3`, place `Song.lrc` or `Song.txt` in that same folder.
LRC provides line timestamps; plain text is available through the lyrics API.
The bundled web player renders synchronized lyrics.
Richer formats can include word timing and multiple voices. The web player and
OpenSubsonic lyrics API consume these local sources. Navidrome does not fetch
missing lyrics automatically. The shared Beets job currently fetches artwork
only (`fetchart embedart`).

Historical (October 2026 trials, superseded by
[Upgrade and rollback](#upgrade-and-rollback)): a pre-upgrade SQLite backup is
retained in `/data` as `navidrome-before-0.64.2-20261015.db` (SQLite online
backup, quick_check passed). It was the restore point for those trials. For
the current upgrade, the rollback source is `navidrome-before-0.64.2.db`,
written by the (since removed) init container.

The 2026-10-15 trial of 0.64.2 stalled authentication and API requests while
its new artwork workers contended in SQLite on this deployment. Private-cache and rollback-
journal trials did not resolve that (the private-cache DSN was set through the
ignored `ND_DBPATH`). The deployment then stayed on 0.63.2 until task 444
found the cause; see [SQLite on NFS](#sqlite-on-nfs-unix-excl).
The trial database is preserved as
`/data/navidrome-after-0.64.2-trial-20261015.db` before restoring the pre-upgrade
backup and migrating it to 0.63.2.

Verified on 2026-10-15: ArgoCD Synced/Healthy, normal account login, album
browsing and real audio playback, an existing track with 98 synchronized lyric
lines through `getLyricsBySongId`, lyric display and seek updates in the web
player, an empty result for a track without lyrics, and the expected error for
a missing track. The temporary verification account was removed by restoring
the pre-upgrade database. No music files were modified.

On 2026-10-17, another 0.64.2 trial passed `/ping` but an authenticated web
login timed out after 20 seconds. The temporary account was removed with the
native user CLI while the server was stopped. The deployment returned to
0.63.2 with the database and WAL restored from f0's held snapshot
`zdata/enc/nfsdata@zrepl_20261017_084600_000` (08:46 UTC, before the upgrade).
Database changes after that snapshot are absent from the restored database;
the music volume was not changed. The failed trial's database files remain
under `/data/qf3-trial-0.64.2-20261017/`, and its stopped-service snapshot is
`zdata/enc/nfsdata@qf3-navidrome-failed-0642-20261017` (held).

After restoring 0.63.2, a temporary account passed web login (0.04 seconds),
Subsonic album/song browsing, and an original audio stream (65,536 bytes).
Invalid credentials and a missing track were rejected. The account was then
deleted with the native CLI while the server was stopped.

Rechecked upstream on 2026-10-19 and again on 2026-11-08: 0.64.2 is still the
latest stable release (digest `sha256:38dc2727...`).
