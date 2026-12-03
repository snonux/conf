# goprecords on f3s

This directory contains Docker image and Kubernetes deployment config for `goprecords`.

## Image workflow

Build and push to the private NodePort registry:

```bash
cd /home/paul/git/conf/f3s/goprecords
GOPRECORDS_TAG=<app version>-runtime<YYYYMMDD> just build-push
```

`docker-image/Justfile` builds the source's `test` stage (vet, unit and
fixture tests as a non-root user) before the `runtime` stage. The source
Dockerfile pins the Go and Alpine bases by digest. Every rebuild gets a NEW
immutable tag; never re-push a deployed tag.

Current image (app v0.6.3 rebuilt on Go 1.27.4, Alpine 3.24.4, task ds4):

- pushed as `r0.lan.buetow.org:30001/goprecords:0.6.3-runtime20261203`
  (from the laptop through `kubectl -n infra port-forward
  svc/docker-registry-service 35000:5000` as `localhost:35000/...`)
- deployed as `registry.lan.buetow.org:30001/goprecords:0.6.3-runtime20261203`
  (manifest `sha256:2d6b7ab8c632219bf1ed26ebdba58fe9efdf4201bbbd0cd4fe502e5e3544eb54`)

The previous image `goprecords:0.6.3-runtime20261114` (Go 1.27.3, manifest
`sha256:3f52e0c8c79fa14638734b9760bac6619a64b2a515c6885d6d437c22b1d03066`)
stays in the registry for rollback; `goprecords:0.6.2` (Go 1.21.13, Alpine
3.20.10) only for emergencies.

## Updating the image safely

The Deployment is a single `Recreate` writer on the NFS stats tree, which also
holds `goprecords-auth.db` (client key hashes). Hosts upload hourly at :00,
:04, :15, :17 and :19, so roll out between minute 21 and 52. Before switching
images: hold Argo automated sync for this app, scale to 0, take a held ZFS
snapshot of `zdata/enc/nfsdata` on the CARP master, and archive the stats tree.
Never roll back the shared NFS dataset; restore only this stopped tree.

## Runtime config

The container runs daemon mode:

- `-daemon`
- `-listen=:8080`
- `-stats-dir=/data/stats`

Data persistence:

- PVC: `goprecords-stats-pvc`
- Mount path: `/data/stats`
- Auth DB defaults to `/data/stats/goprecords-auth.db`

## Endpoints

- `/health` (liveness)
- `/livez` (liveness)
- `/readyz` (readiness)
- `/report` (HTTP read API)
- `/upload/{host}/{kind}` (upload API)
