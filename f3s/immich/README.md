# Immich

Photo/video backup, `https://immich.f3s.buetow.org` (LAN ingress in
`ingress-lan.yaml`). Namespace `services`. ArgoCD app `immich` has two
sources: `f3s/immich/helm-chart` (PVs/PVCs, PostgreSQL with pgvector,
Traefik middleware, LAN ingress) and upstream chart `immich` 0.14.0 from
`oci://ghcr.io/immich-app/immich-charts/immich` (release `immich`: server,
machine learning, Valkey). Server and machine learning images are pinned to
`v4.0.1` in the ArgoCD application. Valkey is `9.2.2-alpine`, pinned by
digest. PostgreSQL is 19.0 with VectorChord 1.5.0 and pgvector 0.8.7.

The Application is applied with `kubectl apply` (no app-of-apps), so a
change to `../argocd-apps/services/immich.yaml` (chart version, image tags,
values) takes effect only after the push *and* that apply. Changes under
`helm-chart/` sync from Git on their own.

| Volume | Size | hostPath |
|---|---|---|
| library | 500Gi | `/data/nfs/k3svolumes/immich/library` |
| ml-cache | 10Gi | `/data/nfs/k3svolumes/immich/ml-cache` |
| postgres | 20Gi | `/data/nfs/k3svolumes/immich/postgres` |
| valkey | 1Gi | `/data/nfs/k3svolumes/immich/valkey` |

App volumes are owned 911:911; PostgreSQL manages its data as UID 999.
Only `postgres.yaml` is ours, so only it has the NFS
sentinel check. Valkey instead has a liveness probe that also writes to
`/data`, so a stale NFS handle after a CARP failover restarts it.

## First install

On the storage host, check the exported dataset is mounted and writable
before creating any of these paths. Never create a sentinel on a client's
local filesystem.

```sh
mkdir -p /data/nfs/k3svolumes/immich/{library,ml-cache,valkey,postgres/pg19}
chown 911:911 /data/nfs/k3svolumes/immich/{library,ml-cache,valkey}
chown 999:911 /data/nfs/k3svolumes/immich/postgres{,/pg19}
chmod 0700 /data/nfs/k3svolumes/immich/postgres{,/pg19}
touch /data/nfs/k3svolumes/immich/postgres/.nfs-sentinel
kubectl create secret generic immich-db-secret \
  --from-literal=password='...' -n services     # before postgres first starts
kubectl apply -f ../argocd-apps/services/immich.yaml
```

Create the admin account in the web UI on first visit.

## Operate

```sh
just status | port-forward [2283] | sync | argocd-status
just logs-server | logs-ml | logs-postgres | logs-valkey
just restart            # server + ml
just restart-server | restart-ml | restart-postgres | restart-valkey
kubectl exec -n services -it deployment/immich-postgres -- psql -U immich -d immich -c '\l'
```

Rotate the DB password: recreate `immich-db-secret`, then

```sh
kubectl exec -n services -it deployment/immich-postgres -- \
  psql -U immich -d immich -c "ALTER USER immich WITH PASSWORD '...';"
kubectl rollout restart deployment -l app.kubernetes.io/instance=immich -n services
kubectl rollout restart deployment/immich-postgres -n services
```

## Immich 4 and PostgreSQL 19 (2026-12-27, task uf5)

The database container mounts only the `pg19` subdirectory of the same
PVC. Its data lives at `pg19/19/f3s` relative to the PVC. The init container
still checks the NFS sentinel at the root. The PG19 image refuses to
initialize a new cluster alongside the PG16 files at the root. The PG18
data in `18/f3s` remains available for rollback. Pre-create `pg19` as
UID 999. Kubelet otherwise creates it root-owned with mode 0700 on this
volume, preventing the PostgreSQL process from entering the directory.

Before the switch, the same database dump restored on both PostgreSQL
versions with matching counts for all 85 tables and no invalid indexes.
The isolated API workers started on their respective restores, 3.4.2 on
PG18 and 4.0.1 on PG19. Chart 0.14.0 resolves its schemas locally with
Helm 4.3.3, which rejects 0.13.4's external schema reference.

For recovery, first pause Argo auto-sync, stop the server and ML workers
and preserve any new writes. Restore the previous database deployment
from `a07e7745` (including the old volume mount and PGDATA) to use the
retained PG18 cluster. If needed, restore the quiesced dump to a fresh
PG18 cluster instead. Restore the matching Valkey state with the old
image while writers are stopped. Use the archived 0.13.4 render for the
old workloads if the controller cannot render that chart. Check counts,
indexes, mount markers and the version before resuming traffic. Reconcile
new writes and ensure Git renders the recovered state before resuming sync.
The private backups and renders are in `~/.local/state/conf/uf5-20261227/`
on earth. Never roll back the entire shared NFS dataset for this app.

## Upgrade to v3.4.2, chart 0.13.4, PostgreSQL 18.7 (2026-12-03, task bs4)

- **Chart:** the HTTP repo stops at 0.12.0; 0.13+ is OCI only, so the
  source is `oci://ghcr.io/immich-app/immich-charts/immich` with `path: .`
  (the kube-prometheus-stack shape). 0.13's strict values schema rejects
  `size`/`storageClass` next to `existingClaim`; they never rendered, so
  they were dropped. With the same values, the 0.12.0 to 0.13.4 render
  (bjw-s common v5) differs only in the `app.kubernetes.io/version` and
  `helm.sh/chart` labels on metadata. Selectors and pod templates are
  unchanged, so Valkey was not restarted. Before the next chart bump, run
  `helm template` on both versions with the Application's values and diff
  the output.
- **Server/ML:** v3.4.2 ran three migrations (`AddPasskeyTable`,
  `AddUpdateIdIndexes`, `AddAssetOwnerIdUpdateIdIndex`) and reported no
  schema drift. The FUTO Backups bootstrap created its tables and
  `/data/backups/yucca`. It has no backends or schedules, and its new master
  key only matters once FUTO Backups is configured. On startup the server
  also re-imported geodata (229,133 to 229,324 places).
- **PostgreSQL 18.7:** the image `immich-postgres:18.7-vchord1.1.1-pgvector0.8.7`
  (manifest `sha256:a21d7732…`) is the unmodified upstream bundle
  `ghcr.io/immich-app/postgres:18-vectorchord1.1.1-pgvector0.8.7@sha256:4925961e…`.
  Since 2026-12-01 that bundle ships PG 18.7 and pgvector 0.8.7, so our
  package pins were dropped. `vchord.so` is byte-identical to the 18.6 image.
  The same PGDATA was reused: same major version and same glibc 2.36, so no
  collation change. Following the
  [18.7 notes](https://www.postgresql.org/docs/release/18.7/), all seven GIN
  `gin_trgm_ops` indexes were reindexed. There is no `gist_trgm_ops` index,
  and the only `bpchar` column is `CHAR(2)`, which is not at risk. Stay on
  PG 18, because VectorChord has no PG 19 build.
- **Procedure:** first a trial on the laptop. A live dump was restored into
  the new image and Immich v3.4.2 was run against it with the api worker
  only, on an internal podman network. Then, live: Argo auto-sync was
  removed, server and ML were scaled to 0, and a quiesced dump was taken.
  Next `kubectl set image` moved PostgreSQL to the Git tag. Finally
  `kubectl apply` of the Application switched the chart and tags and
  restored `{prune: false, selfHeal: true}`. Downtime was 20:44 to
  20:47:37 UTC.
- **Checks:** all key counts are unchanged: 90,058 assets, 2 users,
  1 album, 309 people, 15,130 faces and 80,340 smart-search rows. The only
  other diffs are new tables and migration rows. There are no invalid
  indexes. clip_index top-50 through the index equals the exact result.
  `/api/server/ping` and `/api/server/version` (3.4.2) answer via the
  service, the public ingress and the LAN ingress. These also passed:
  statistics (79,405 photos, 5,851 videos, 146,067,998,232 bytes),
  thumbnail and original reads, and ML-backed smart search. A wrong or
  missing API key gets 401. ML `/ping` returns pong. Queue counters and
  the faceDetection pause are unchanged. ArgoCD reports Synced/Healthy.
- **Backup:** `~/.local/state/conf/bs4-20261203/backup/immich-before-v3.4.2-pg18.7.dump`
  (312,648,438 bytes, SHA-256 `735bb828…`). It was taken quiesced on 18.6
  with v3.3.6. `pg_restore --list` reads it, and a full restore into a
  scratch container reproduced every table count.
- **Rollback:** migrations are forward-only, so a rollback restores that
  dump into PostgreSQL 18.6 and runs v3.3.6 on it. Applying the Application
  turns `automated` (selfHeal) back on, because the file in Git carries it,
  so that apply is the last step:
  1. Hold GitOps: `kubectl -n cicd patch application immich --type json
     -p '[{"op":"remove","path":"/spec/syncPolicy/automated"}]'`. A Git
     revert alone does not hold it: the server and ML tags live in the
     Application, which only `kubectl apply` changes.
  2. Stop server and ML: `kubectl -n services scale deploy immich-server
     immich-machine-learning --replicas=0`.
  3. In Git, without applying: the database image back to
     `18.6-vchord1.1.1-pgvector0.8.7` (`helm-chart/templates/postgres.yaml`),
     the server and ML tags back to v3.3.6 (`../argocd-apps/services/immich.yaml`);
     commit and push. The PV `hostPath` is immutable: keep the path and
     move the current PGDATA contents aside into a dated sibling directory
     on the NFS server, so the database starts empty.
  4. Database only: set the live immich-postgres Deployment to the 18.6
     image (`kubectl set image`, the same value now in Git), let it
     initialise the empty PGDATA, and restore the dump into it.
  5. `kubectl apply -f ../argocd-apps/services/immich.yaml`: this turns
     `automated` back on; selfHeal syncs Git (18.6, v3.3.6) and scales
     server and ML up again. Verify ping, version and counts.

  Account for writes made since 2026-12-03 20:44 UTC. A PostgreSQL-only rollback to
  18.6 needs no restore, since it is the same major version and the same
  extension versions. Never roll back the shared NFS dataset.

## pgvector 0.8.7 (2026-11-09)

The database image is now `immich-postgres:18.6-vchord1.1.1-pgvector0.8.7`
(manifest `sha256:0bddd210…`, config `be61f9a3…`). It is the previous image
plus the pinned PGDG package `postgresql-18-pgvector=0.8.7-1.pgdg12+1`. It
uses the same base digest and PostgreSQL 18.6 packages, and an identical
`vchord.so`. The SQL extension was then raised with
`ALTER EXTENSION vector UPDATE`. Immich only updates `vchord` itself, never
its `vector` dependency. The update scripts from 0.8.5 to 0.8.7 contain only
comments.

Compatibility: [pgvector 0.8.7](https://github.com/pgvector/pgvector/blob/v0.8.7/CHANGELOG.md)
is the latest tag. Immich v3.3.6 accepts `vector >=0.5 <1`, and its
[standalone Postgres docs](https://docs.immich.app/administration/postgres-standalone)
say VectorChord works with pgvector `>= 0.7, < 0.9`. VectorChord 1.1.1
remains the latest release. At the time, upstream's bundle still shipped
0.8.5 because its Renovate rule watched GitHub releases
([base-images#405](https://github.com/immich-app/base-images/issues/405)).
Upstream shipped 0.8.7 on 2026-12-01, and the image returned to it with
PG 18.7 (see above).

Before the live change, a copied-database trial ran the same sequence.
Restore with the old image, switch to the new binary, then `ALTER`. Data,
indexes and search did not change. Immich v3.3.6 started cleanly against the
upgraded copy. Live, the server and ML were scaled to zero for about
2.5 minutes. A quiesced dump was taken and proven to restore into a scratch
PostgreSQL with identical results. Then the image was set and the `ALTER`
applied. Checks across the change:

- All 72 table counts were unchanged.
- No index was invalid. `clip_index` and `face_index` (vchordrq) returned
  the same top-50 results through the index and by exact search.
- Updates to `vector` 0.8.8 and back to 0.8.5 were rejected.
- No schema drift was reported.
- Authenticated reads, smart search, thumbnail and original reads were
  unchanged. Wrong and missing API keys were rejected.
- Queue pause states and counters were unchanged.

Rollback: never return to the 0.8.5 image, because there is no downgrade
path. Stop the server and ML, then restore
`~/.local/state/conf/a44-pgvector-20261109/backup/immich-before-pgvector0.8.7.dump`
(311,652,221 bytes, SHA-256 `da60d9e8…`) into a fresh PGDATA on the old
image. Account for writes made since 2026-11-09 09:14 UTC. Never roll back
the shared NFS dataset. First change `postgres.yaml` in Git (old image tag and
the fresh PGDATA path) and push it, or hold Argo auto-sync for `immich`;
otherwise selfHeal reverts a kubectl-only rollback to the 0.8.7 image. Immich
itself does not check the vector version (only VectorChord's range), so it
would not flag a wrong image.

## Patch verification (2026-11-08)

Updated server and ML to [v3.3.6](https://github.com/immich-app/immich/releases/tag/v3.3.6)
and Valkey to [9.1.3](https://github.com/valkey-io/valkey/releases/tag/9.1.3).
The chart remains 0.12.0. PostgreSQL remains 18.6 with VectorChord 1.1.1
and pgvector 0.8.5. All three new images were cached and checked through CRI
on r0-r2 before rollout. Helm rendering and server-side dry run passed.

Verified runtime versions, authenticated APIs, ML-backed smart search, original
photo/video bytes and thumbnails, and a unique PNG upload/download/thumbnail
round trip. The owned test image and its queued face-detection job were removed.
Invalid API credentials were rejected. Library totals remained 79,170 photos,
5,805 videos and 139,274,748,846 bytes; queue pause states, paused backlogs and
failure counts were preserved. Valkey PING, owned SET/GET/DEL and saved-RDB
validation passed. Automatic sync was restored to its original policy;
ArgoCD reports Synced/Healthy.

The server and ML were stopped for coherent database/queue backups. The private
directory `~/.local/state/conf/j34-app-upgrades-20261107/` contains
`immich-before-v3.3.6.dump` (311,603,739 bytes),
`immich-valkey-before-9.1.3.rdb` (16,162,760 bytes), their verified hashes and
archive checks in `immich-backups-ready.json`, plus the previous Application
and Deployment objects. Restore only with writers stopped and after accounting
for changes since the backup. No source push was performed.

## Upgrade verification (2026-10-17)

Upgraded the server and machine-learning images from v3.0.3 to v3.3.3.
Helm rendering and Kubernetes server-side validation passed. Both deployments
rolled out on r0/r1; ArgoCD reported Synced/Healthy. PostgreSQL migrations
completed with no schema drift. The pre-upgrade custom-format database dump
is retained outside git at
`~/.local/state/f3s/immich-upgrades/20261017-v3.3.3/pre-upgrade.dump`.

Verified public HTTPS (IPv4 and IPv6), LAN HTTPS, authentication, library
statistics, albums, people, external libraries, original photo/video reads,
photo thumbnails, video playback, and ML-powered smart search. A disposable
PNG upload round-tripped byte-for-byte and completed metadata extraction and
thumbnail generation, then was deleted. Library counts and usage stayed at
78,958 photos, 5,763 videos, and 134,291,943,729 bytes.

r2 was already unreachable to Kubernetes, but its orphaned Immich worker
was still consuming Valkey jobs and failing PostgreSQL DNS lookups. A temporary
`immich-valkey-quarantine-r2` NetworkPolicy on Valkey allowed verification using
r0/r1. **The policy was deleted after verification; r2 is unblocked.** r2 repair
is handled separately. Face detection was already paused and remains paused;
queue snapshots record the existing backlog and failures. Final queue counts
and pause states match the baseline, with no active or waiting jobs.

## Valkey security patch (2026-10-19)

The Application overrides the upstream chart's Valkey 9.1.0 with
`9.1.2-alpine`, pinned to the published multi-architecture digest. Valkey 9.2
is still a release candidate. Runtime 9.1.2, PING, write/read/delete, and RDB
persistence checks pass. All 19 queue counts and pause states match the
pre-upgrade baseline, including the paused face-detection queue and existing
failed jobs. Immich server version and ping APIs remain healthy.

A checked, point-in-time RDB backup (57,412 keys, 16,086,907 bytes) is private at
`~/.local/state/f3s/xf3-20261019/immich-valkey-pre-9.1.2.rdb` on the controller
(directory 0700, file 0600). SHA-256:
`4debb592b90df38b0795ab8b3d1a9b60d75017ec3aeee07ff209624d458917f4`.
For rollback, stop Immich writers and Valkey before restoring that RDB into
the Valkey PVC and returning the Application image to the old
`9.1-alpine@sha256:34f4f659e02a67cfdf3995d11ae432219c936005055b2cd39a042e86280e053e`
(runtime 9.1.0). Restoring the RDB loses queue changes since the backup;
photo files and PostgreSQL are separate and were not rolled back.

## PostgreSQL upgrade (2026-10-17)

PostgreSQL 16 was dumped and restored into PostgreSQL 18.6, with
VectorChord 1.1.1 and pgvector 0.8.5. Asset/user/album counts stayed at
89,359 / 2 / 1. Both Immich deployments returned healthy.

The current data directory is `/var/lib/postgresql/18/f3s`, under the
existing PostgreSQL PVC. The old PG16 files remain at the PVC root.
The private custom-format dump is
`~/.local/state/f3s/qf3-20261017/immich-pre-pg18.dump`. Retention removed
the ad hoc stopped-database snapshot. The surviving pre-upgrade snapshot on
f0 is `zdata/enc/nfsdata@zrepl_20261017_084600_000`, now protected by a ZFS
hold; PostgreSQL was running when it was taken.
Rollback requires returning to the old image, mount path, and PGDATA and
accounting for writes made since the restore.

The image is built from `docker-image/postgres/Dockerfile`. Since
2026-12-03 it is the upstream bundle pinned by digest, unchanged. Until then
it pinned PGDG packages for PostgreSQL 18.6 and pgvector 0.8.7 on top of an
older bundle. Build and push under a new tag. Never overwrite an existing
tag, because the Deployment's default IfNotPresent policy keeps using cached
copies on the nodes. The registry NodePort refuses the laptop, so push
through a port-forward:

```sh
TAG=18.7-vchord1.1.1-pgvector0.8.7
podman build -t localhost:35000/immich-postgres:$TAG docker-image/postgres
kubectl -n infra port-forward svc/docker-registry-service 35000:5000 &
podman push --tls-verify=false localhost:35000/immich-postgres:$TAG
# Deployment pulls registry.lan.buetow.org:30001/immich-postgres:$TAG
```

The upstream image rejects NFS by default. `IGNORE_DATABASE_FSTYPE=true`
retains this cluster's storage arrangement: hard-mounted NFSv4, FreeBSD
`vfs.nfsd.async=0`, ZFS `sync=standard`, and PostgreSQL `fsync=on`.
These match [PostgreSQL's NFS requirements](https://www.postgresql.org/docs/18/creating-cluster.html#CREATING-CLUSTER-NFS).
