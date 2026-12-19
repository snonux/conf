# assistants on f3s

Personal LLM bots (https://github.com/snonux/assistants, checkout
`~/git/assistants`) at https://assistants.f3s.buetow.org and
https://assistants.f3s.lan.buetow.org. Namespace `services`, Deployment
`assistants`: one pod, two containers from one image.

Since 0.5 a second Deployment, `assistants-browser`: one pod with the
browser daemon and its Chromium (`assistants-browserd`, the image
`assistants-browser`). Only the server talks to it. Its pod runs under
the seccomp profile `assistants-browser.json`, which the `rnodes_seccomp`
recipe installs on r0-r2 from `f3s/r-nodes/assistants-browser.json`.

- `server` (uid 1001): API, web UI and the LLM proxy. The only container
  with the Secret.
- `agent` (uid 1000): runs the bots (pi). Treated as hostile: no Secret,
  config volume read-only, and the pod's NetworkPolicy lets it reach the
  internet and DNS only, not the LAN, other pods or the API server.

## Layout

- `helm-chart/`: the site chart. `charts/assistants` is the generic chart,
  vendored with `just vendor` (in `docker-image/`); `templates/` adds the
  NFS volumes, the two routers; `values.yaml` pins the
  image.
- `docker-image/Justfile`: build from a tag of the checkout, push, vendor,
  e2e.
- `../argocd-apps/services/assistants.yaml`: the Argo CD Application.

## Login

One password (Secret `assistants-secrets`, key `password`): foostore
`pass/assistants.f3s.buetow.org.txt`. The web UI asks for it once; the
Android app and the terminal client send it as `X-Assistants-Token`.
There is no Traefik basicAuth in front; the server throttles wrong
guesses.

`assistants-secrets` also holds `ollama-api-key` and `openrouter-api-key`,
and since 0.5 `browser-token` (between the server and the browser pod) and
`vault-key` (the saved logins are encrypted with). The Secret is not in
git; the two keys of 0.5 were generated straight into it.

## Storage

Static hostPath PVs on NFS, created on f0 before the first start:

| Path | Owner | Mode | Holds |
|---|---|---|---|
| `/data/nfs/k3svolumes/assistants/home` | 1000:1000 | 0750 | the bots' directories: memory, chats, uploads, trash |
| `/data/nfs/k3svolumes/assistants/config` | 1001:1001 | 0755 | bot profiles, skills, prompts, usage count |

Each has a `.nfs-sentinel` (mode 0644); init containers and liveness
probes check it (`../docs/nfs-sentinel-initcontainer.md`).

## Release

1. Tag in `~/git/assistants` (`vX.Y.Z`), set `ASSISTANTS_REF`, `DATE` and
   `REVISION` in `docker-image/Justfile`.
2. `kubectl -n infra port-forward svc/docker-registry-service 35021:5000`
   in another terminal, then `just f3s`, `just f3s-browser` and
   `just vendor` (which also copies the seccomp profile for the
   `rnodes_seccomp` recipe).
3. Put the tag and the printed digests into `helm-chart/values.yaml`
   (both images), commit and push; Argo CD syncs. The pod is replaced
   (Recreate): answers in flight are cut off, chats and memory stay.
4. `just e2e`.

The public name is in `f3sHosts` (`gonf/frontends/data.go`): DNS, the
certificate and the relayd route come from the frontend recipes.
