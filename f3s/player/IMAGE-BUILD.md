# Player image acceptance

## v0.27.1 — 2026-12-24

The player 0.1.32 and xplayer 0.1.27 charts pin
`registry.lan.buetow.org:30001/player:a0a615fb` from release v0.27.1
(`a0a615fbc9d64c9b22bb4cb2a4c6ffad2f77be81`). The registry manifest digest is
`sha256:f898374f9e53e49e6629a5cbb6a3ea54706d5c017e4c14117442a17cd7b20abf`. The build uses the pinned Dockerfile
and a clean export of player-server. The push created only the new tag.

Both instances keep SQLite rollback journaling and full synchronization.
[SQLite WAL requires local storage](https://www.sqlite.org/wal.html) and
the database volumes use NFS. Keep the explicit transcode cache path when
setting pragmas in DB_PATH. The new image migrated a sample v0.26.1
database as UID 65534. SQLite quick_check, the catalog triggers, the new
tag index, journal mode, health, readiness and login page checks passed.

Before upgrading each instance, stop its writer and back up media.db.
If a downgrade is necessary, restore the matching pre-upgrade database
while the writer is stopped. Keep the trash-test instance separate.

## v0.26.1 — 2026-12-13

Player and xplayer run registry.lan.buetow.org:30001/player:bddcaaa8, built
from source release v0.26.1 (bddcaaa8f073ff9fd1d2b6a8897515e5bd7cb818).
Local podman image id (config):
sha256:74af4a5a9fe01acb21cdb031db20db13f9127dc3b75e0557442e795a5c509ba9.
Registry digest, from both pods' imageID:
sha256:6f6f757ad9e4925ea93e9addd2e68fe6865183ef5737a56ee488998a38c4760f.
The tag answered 404 before the push. `latest` was not touched. Same
Dockerfile, CPU/memory limits and labels as the v0.26.0 build. Charts
player 0.1.31 and xplayer 0.1.26 (conf 289559c).

v0.26.1 adds a per-user `hidden_sets` table (`CREATE TABLE IF NOT EXISTS`
on startup). Both live databases have that table. Each `media.db` was
copied beforehand to `media.db.pre-0.26.1-20261213` (player sha256
9d5be822f62d928e20347cbaff79bf4d54b7a7a71c6a1804938477ea263378f0, xplayer
sha256 4c27e04e68cee31fe1132698177daa1fbd45ba9b49918fc66b697863ce7ea0cc).

After the rollout both Argo apps were Synced/Healthy, both pods logged
version=0.26.1, ran as UID 65534 with `/data` writable, and healthz/readyz
returned 200 (bad login 401). Startup scans finished with new_media=0.
The isolated trash-test manifest still pins `player:2ef55a75` and was not moved.

## v0.20.0 on Go 1.27.4 — 2026-12-03 (task ds4)

Player and xplayer run registry.lan.buetow.org:30001/player:021e6fe-runtime20261203,
the same source release v0.20.0:021e6fee04be918286d06f24a28de606bdaabc9a rebuilt
with this Dockerfile's builder moved from golang:1.26-alpine (Go 1.26.10) to
golang:1.27.4-alpine (security release), pinned by digest; the Alpine 3.24.4
runtime pin is unchanged (ffmpeg 8.1.4). Registry manifest:
sha256:d5ff26ae5df86c94287e231fbab13300c6a212e7b43924815a65fe02bea21e12.
Build context: `git archive 021e6fe player-server`, same CPU/memory limits
and labels as before; latest was not touched.

The Go suite passed except `internal/mediatype` TestMIMETypeForExt (mkv,
webm), which fails identically on Go 1.26.10 and 1.27.3: a stale test at
021e6fe, not a toolchain regression. It pinned the author host's
shared-mime-info answers; the runtime image has no OS MIME database, so
Go's built-in table answers the common types (mp4, webm, mp3, flac, wav, m4a,
ogg, opus and the images, with the same values) and the code's fallback table
serves the rest (mpg/mpeg, mkv, avi, mov, wmv, asf, flv, aac, m4b, wma). Fixed in player 5977f16e and 2516b8a2 (task 1t4): the system lookup
is now an injectable variable and the tests stub it, once empty (every case
must hit the fallback) and once with a sentinel (the system answer wins);
behaviour is unchanged, so no rebuild. A disposable nonroot instance on a
fresh DB answered healthz/readyz 200, logged version=0.20.0, ran as UID
65534 and the binary reports go1.27.4. No schema change. Held snapshot
before the chart push: zdata/enc/nfsdata@ds4-before-player-xplayer-20261203,
hold ds4-player-xplayer. Charts player 0.1.24, xplayer 0.1.22. Rollback is
the 021e6fe tag.

On 2026-12-04 (task 1t4) the isolated player-trash-test instance moved to
the same image, pinned by tag and digest in
~/git/player/player-server/k8s/test-trash/instance.yaml (kubectl-applied,
not Argo). It runs version=0.20.0, Ready, UID 65534, and its Chrome+Firefox
trash suite passed 6/6 (player fc169b07). Its ~40 restarts since 2026-11-09
were r2 reboots, not the old image: exit 255 `Unknown` with the init
container restarting too, and r2 logged 41 boots since the pod started.

## v0.20.0 — 2026-11-09

Player and xplayer run registry.lan.buetow.org:30001/player:021e6fe, built from
source release v0.20.0:021e6fee04be918286d06f24a28de606bdaabc9a.
OCI config ID: sha256:162900a3e107618f88424283797c66e9ab771900acb2b4732985c6485c6852d9.
Registry manifest: sha256:93966ca5afcad5ade87552c408e9f295184ce04fc1820d545eb2eaef29130511.

Same Dockerfile, build limits and labels as v0.19.0; the tag answered 404
before the push and latest was not touched. The release changed only web JS
(podcast episode delete) and the version, with no schema change, so both
charts (player 0.1.23, xplayer 0.1.21) were pushed together without an Argo
hold or snapshot. Each live `media.db` was copied beforehand to
`media.db.pre-0.20.0-20261109` on its data volume, with a matching SHA.

Before: Go tests and 119 web JS tests passed. After: both apps
Synced/Healthy, pods on the manifest above logging version=0.20.0, healthz
and readyz 200, UID 65534. The isolated trash-test instance was moved to the
same digest and its Chrome+Firefox suite passed 6/6.

## v0.19.0 — 2026-11-09 (task j54, superseded)

Player and xplayer run registry.lan.buetow.org:30001/player:4cf7f5d, built from
source release v0.19.0:4cf7f5d1f8927c9947dc6b55a4c72c6807265869.
OCI config ID: sha256:07fbcac00de0744c642d8f521ec6569d80fd670be06996fe53eff4ed9ce92d00.
Registry manifest: sha256:c4b2f8dc3217151767fd95a6b56b248593631ddf23313eeb8b903295b83a3734.

The adjacent Dockerfile was not changed. Its bases were still the newest:
golang:1.26-alpine resolved to the same digest (Go 1.26.10), and Alpine
3.24.4 was the latest release. The build context was the exact release's
player-server directory, with `--cpu-period=100000 --cpu-quota=200000
--memory=8g` and the labels org.opencontainers.image.version=0.19.0 and
org.opencontainers.image.revision=<full SHA>. The new tag was published
only after the registry answered 404 for it. latest was not touched.

Checks before the live upgrade:

- The full Go race suite (PLAYER_REQUIRE_FFMPEG=1) and the 117 web JS tests
  passed.
- A disposable nonroot fixture passed: version, health/ready, UID 65534 and
  401s. It also checked the new cross-origin guard: a cross-site POST with
  the session cookie gets 403, a same-origin logout gets 204.
- The exact config ID was found on r0, r1 and r2.
- v0.19.0 opened consistent copies of both databases twice. All 41 tables
  kept every original row and column. The only new object is the
  `schema_migrations` bookkeeping table. Downgrades are not supported.

Rollout was serial, xplayer first. For each instance, under the live-rollout
lock:

1. Hold Argo automated sync for that app only.
2. Stop the writer.
3. Take a held f0 snapshot.
4. Archive the stopped database, download it and check its SHA.
5. Push the chart (conf 073f34d for xplayer, e043383 for player).
6. Restore the exact `{prune: true, selfHeal: true}` policy, so Argo syncs.

Both instances then passed these checks:

- They report 0.19.0 and run the exact config ID.
- The existing login, set IDs and ranged media bytes match the baseline.
- The cross-site POST gets 403.
- The users-row fingerprint and every table count are unchanged.
- SQLite quick_check is ok.
- No active media row was retired.

Snapshots on f0's zdata/enc/nfsdata:

- j54-before-xplayer-v019-20261109, hold j54-xplayer-v019-upgrade
- j54-before-player-v019-20261109, hold j54-player-v019-upgrade

From v0.19.0 on, an admin full Rescan soft-deletes the media of a set whose
directory has gone. The startup inventory does not. Every set row had its
directory at upgrade time.

## v0.18.0 — 2026-11-08 (task j34, superseded)

The image was player:7466f0e, config sha256:cad1ae66..., manifest
sha256:b45891f1.... Its snapshots j34-before-{xplayer,player}-v018-20261108
are still held.

## Recovery

NEVER roll back the shared NFS dataset. To recover, stop the selected
instance and restore only its data or tree. Keep the writes made after the
upgrade, and check that the schema is compatible. The private DB archives,
hashes and receipts are under
~/.local/state/conf/j54-player-v019-20261109/ (v0.19) and
~/.local/state/conf/j34-app-upgrades-20261107/player-v018-* (v0.18). They
contain private user data and must never enter Git.
