# File Browser

`https://filebrowser.f3s.buetow.org` (LAN: `filebrowser.f3s.lan.buetow.org`).
Namespace `services`, ArgoCD app `filebrowser`. First login `admin`/`admin`;
change it.

Runs a patched build of the fork `~/git/filebrowser` (`snonux/filebrowser`),
not the upstream image: upstream was archived on 2026-09-01 and left published
security advisories unfixed. The image lives in the f3s registry, tagged with
the fork's server release; a rebuild of the same release adds `-runtime<date>`
(currently `v2.63.26-runtime20261224`, built with Go 1.27.4, BusyBox 1.38.0-musl runtime
and Alpine 3.24 fetcher). The previous image is `v2.63.25-runtime20261203`.

On first start, v2.63.26 migrates the database from format 2 to 3. It flips
the stored direction for names to preserve the order users see. Back up
the database with the writer stopped before upgrading. For rollback, stop
the writer and restore the matching pre-upgrade database with the previous
image. Review any settings or user changes since the backup first.

Volumes under `/data/nfs/k3svolumes/filebrowser/`: `data` (50Gi, also served
by [WebDAV](../webdav/README.md)), `database` (1Gi), `config` (1Gi). Create
them once, owned 1000:1000, mode 775:

```sh
mkdir -p /data/nfs/k3svolumes/filebrowser/{data,database,config}
chown -R 1000:1000 /data/nfs/k3svolumes/filebrowser/
chmod -R 775 /data/nfs/k3svolumes/filebrowser/
```

```sh
just status | logs [lines] | port-forward [8080] | sync | argocd-status | restart
```

## Build and deploy a new image

The pod runs as UID 65534. Preserve the executable bit and read access
for other users on the container scripts when unpacking the source. Run
the image with its default entrypoint as UID 65534 before deploying it.

The frontend needs Node >= 24 and pnpm, so it is built in a container; the
`Dockerfile` then packages the locally built binary.

```sh
cd ~/git/filebrowser
go test ./... && go vet ./...

podman run --rm -e CI=true -v "$PWD/frontend:/src:Z" -w /src docker.io/library/node:24-alpine \
  sh -c 'corepack enable && pnpm install --frozen-lockfile && pnpm run build'

TAG=$(git describe --tags --exact-match --match 'v*')
VERSION=${TAG#v}
COMMIT=$(git rev-parse --short HEAD)
CGO_ENABLED=0 go build -trimpath -o filebrowser -ldflags="-s -w \
  -X github.com/filebrowser/filebrowser/v2/version.Version=$VERSION \
  -X github.com/filebrowser/filebrowser/v2/version.CommitSHA=$COMMIT" .

podman build -t filebrowser:$TAG .
podman tag filebrowser:$TAG r0.lan.buetow.org:30001/filebrowser:$TAG
podman push --tls-verify=false r0.lan.buetow.org:30001/filebrowser:$TAG
```

`CI=true` stops pnpm aborting (no TTY) when an old `node_modules` exists.

Then set the version in `helm-chart/Chart.yaml` (`appVersion`) and
`helm-chart/templates/deployment.yaml` (`image`), commit, push the commit to `master` on the `forgejo` remote
(`git push forgejo HEAD:refs/heads/master`), and run `just sync`. The
Codeberg remote is archived. Running the image locally as a
non-root user needs `--sysctl net.ipv4.ip_unprivileged_port_start=0` for port 80.
