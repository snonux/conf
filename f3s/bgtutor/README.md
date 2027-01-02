# bgtutor on f3s

The standalone [bgtutor-mcp](https://github.com/snonux/bgtutor-mcp) server runs
in citizenship mode at `https://bgtutor-mcp.f3s.buetow.org/mcp`.
Release **0.34.0** uses prepared content from
[bgtutor-assets](https://github.com/snonux/bgtutor-assets), `citizenship-test/`.

The connected AI teaches interactive classes using 36 grammar chapters,
reading/listening practice and interview preparation. Six complete practice
and official sample exams have separate answer-key grading. See the server's
`CITIZENSHIP.md` for the teaching plan. The 30 tools include vocabulary drills
and a mistake log for review quizzes, plus automatic study checkpoints. Podcast mode remains
available by starting a separate server with `BGTUTOR_MODE=podcast`.

## Runtime

- Namespace `services`, Deployment `bgtutor`, Service `bgtutor-service`.
- Image `registry.lan.buetow.org:30001/bgtutor:0.34.0`
  (Go 1.27.4, MCP SDK 1.9.1, Debian 13 distroless runtime).
- Secret `bgtutor-secret`, key `BGTUTOR_TOKEN`; retain it when updating.
- NFS volume `/data/nfs/k3svolumes/bgtutor/data`, mounted at `/data`.
- Prepared content is in `citizenship-test/`; personal files are
  `vocabulary/saved.json`, `vocabulary/mistakes.json` and
  `citizenship-progress/saved.json`, `citizenship-progress/study.json` and usage totals.
- A sentinel init container checks NFS, followed by `validate-citizenship`,
  which validates prepared tests before the app starts.
- One replica with `Recreate` prevents concurrent personal-data writers.
- ArgoCD app `bgtutor` in `cicd` follows conf `master` on Forgejo.

Connected clients also sync daily API usage estimates at authenticated
`POST /usage`. Preserve the private ledger in
`citizenship-progress/api-usage.json` with the other learner records.

Requests to `/mcp` require `Authorization: Bearer <token>` or
`?token=<token>`. `/healthz` is public. TLS ends at the f3s frontends;
LAN ingress is `https://bgtutor.f3s.lan.buetow.org/mcp`.
Access logs omit headers, query strings and request bodies.

## Update image and content

Validate the assets with the new binary first. Confirm the CARP master on
f0/f1 before uploading. The commands below assume roaming over WireGuard,
with f0 master; use LAN names and your LAN kubeconfig when on the LAN.

```sh
cd ~/git/bgtutor-mcp
go test -race ./...
go run ./cmd/bgtutor validate --mode citizenship --data-dir ../bgtutor-assets
cd ~/git/conf/f3s/bgtutor
BGTUTOR_REGISTRY=r0.wg0.wan.buetow.org:30001 just build-push
just upload-citizenship /home/paul/git/bgtutor-assets/citizenship-test f0.wg0
```

Builds use rootless Podman and the standalone source checkout. Override
`CONTAINER_ENGINE`, `BGTUTOR_SRC` or `BGTUTOR_REGISTRY` if needed. The upload
copies only prepared content and leaves learner progress, vocabulary and the
NFS sentinel intact. All PDFs, prepared JSON and video/subtitle assets travel
with the folder. Content is reloaded on requests, so content-only updates need
no restart. Uploading without `--delete` also retains existing files: remove
retired prepared files explicitly when needed.

Use a fresh immutable tag for runtime-only rebuilds too; appVersion stays the
application release and the chart version increments. BGTUTOR_TAG can override
the build helper tag. Never overwrite a deployed tag.

For a new release, change the image tag in `docker-image/Justfile`, update
both tags and manifest digests in `helm-chart/templates/deployment.yaml`,
and update `helm-chart/Chart.yaml` and the citizenship smoke test together.
Validate with `helm lint`, `helm template` and a Kubernetes server dry run.
Commit only the workload files and push conf master to Forgejo; ArgoCD deploys
it automatically. See `HANDOVER.md` for verification and rollback.

## Identity and NFS ownership (task c44)

Every container runs as UID/GID 1000:1000, the cluster's NFS data-writer
identity, with `runAsNonRoot`, RuntimeDefault seccomp, no privilege
escalation, all capabilities dropped and a read-only root filesystem. On the
NFS export only the two learner directories belong to that identity:

| Path below `bgtutor/data` | Owner | Mode | Writer |
|---|---|---|---|
| `.`, `episodes/` (episode folders 1001:1001), `.nfs-sentinel` | 0:0 | 0755 / 0644 | none (read-only to the app) |
| `citizenship-test/` (prepared) | 1001:1001 (upload user) | 0755 / 0644 | rsync upload only |
| `vocabulary/`, `vocabulary/saved.json` | 1000:1000 | 0755 / 0600 | app |
| `citizenship-progress/` | 1000:1000 | 0755 | app (creates `saved.json` 0644) |

`fsGroup` is unset on purpose: kubelet does not chown hostPath volumes, so
ownership is managed on the NFS server. The app cannot create files in
`data/`, `episodes/` or `citizenship-test/`. Keep uploads to
`citizenship-test/` world-readable. A restore from backup must keep the
learner files 1000-owned (`doas chown -h 1000:1000`), or the app fails to save.

## Verify

```sh
kubectl -n cicd annotate application bgtutor argocd.argoproj.io/refresh=hard --overwrite
kubectl -n services rollout status deployment/bgtutor --timeout=120s
kubectl -n services logs -l app=bgtutor -c validate-citizenship
export BGTUTOR_TOKEN="$(kubectl -n services get secret bgtutor-secret -o jsonpath='{.data.BGTUTOR_TOKEN}' | base64 -d)"
python3 smoke-test-citizenship.py https://bgtutor-mcp.f3s.buetow.org --write
unset BGTUTOR_TOKEN
```

The smoke test checks authentication, mode/version, all tools, every grammar
chapter, listening assets, all exams, question feedback, incomplete-submission
rejection and the coverage plan. `--write` saves then deletes a unique temporary
vocabulary item. It does not record fake mastery or mock scores. The older
`smoke-test.sh` targets podcast mode and is not appropriate for this deployment.

Refresh the connector's discovered tools after updating from podcast mode.
Keep the existing token; ask the connected AI to start Bulgarian citizenship
preparation. The server's initialization instructions direct its live teaching.

## Go 1.27.4 rebuild — 2026-12-03 (task ds4)

Image0.30.0-runtime20261203-sdk141 (manifest sha256:553b6470...) rebuilds
release0.30.0 with MCP SDK1.4.1 on golang:1.27.4-alpine (security release)
and the refreshed Debian13 distroless nonroot base, both pinned by digest in
bgtutor-mcp. No code or schema change; the race-test target passed. Rollback
is 0.30.0-runtime20261108-sdk141 (Go1.27.3). Recovery snapshot:
zdata/enc/nfsdata@ds4-before-bgtutor-20261203, hold ds4-bgtutor.

## Runtime refresh acceptance — 2026-11-08 (task944)

Image0.30.0-runtime20261108-sdk141 is a maintenance rebuild of release0.30.0 using
pinned Go1.27.3 and Debian13 distroless nonroot bases, plus the merged
MCP SDK1.4.1 security fixes. Both the server and
validate-citizenship init container use the same image. The Go race-test target
includes only the two checked-in sample JSON fixtures; personal libraries and
credentials remain excluded by .dockerignore. Do not overwrite the original
0.30.0 release tag or this immutable runtime tag.

Native backups and verification receipts are private under
~/.local/state/conf/944-bgtutor-20261108/. Recovery snapshot on storage master:
zdata/enc/nfsdata@944-before-bgtutor-sdk141-20261108, hold944-bgtutor-sdk141.
The earlier first-candidate snapshot/hold944-bgtutor-runtime is retained too.
Never roll back shared NFS; stop this writer and restore only its selected
files/tree, preserving later learner changes. For current rollback instructions
see [HANDOVER.md](HANDOVER.md#rollback).

Verify the SDK transport protections read-only, with the existing token in the
environment (never a command argument or log):

```sh
python3 test-mcp-transport-security.py https://bgtutor-mcp.f3s.buetow.org
```

Same-origin discovery must work; untrusted origin and wrong content type must
return403 and415 respectively. The normal citizenship smoke still verifies
all tools/content and authentication. These checks do not record fake progress.

## Everyday Bulgarian

The same authenticated endpoint offers conversation, citizenship and podcast
tools. The binary includes 30 default scenes. An optional
`conversations/scenarios.json` in the data volume replaces the built-ins.
Keep `citizenship-progress/conversations.json` private and backed up alongside
`study.json`. Both files are written by the same single app replica.
