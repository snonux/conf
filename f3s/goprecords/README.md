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

The v0.7.2 image includes the elapsed-time fix for task ki5. It uses Go
1.27.4 and Alpine 3.24.4. The registry tag is immutable.

- Build source [0dc59c3](https://github.com/snonux/goprecords/commit/0dc59c3db220441c4990a1e842ea5c1c82ab3c27)
- Image `registry.lan.buetow.org:30001/goprecords:0.7.2-runtime20261224`
- Manifest `sha256:cae6ee08f0ef1b61ea274ec03d0190be8406b394a39cf283726070209e041b5f`

The image was pushed over a local port forward to
`svc/docker-registry-service` in the `infra` namespace, port 5000.

The previous image `goprecords:0.6.3-runtime20261203` remains in the
registry for rollback. Its manifest is
`sha256:2d6b7ab8c632219bf1ed26ebdba58fe9efdf4201bbbd0cd4fe502e5e3544eb54`.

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
