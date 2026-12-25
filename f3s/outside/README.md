# outside on f3s

The weather and the air outside (https://github.com/snonux/outside,
checkout `~/git/outside`): the web page, and the place where the apps'
lists of places meet. At https://outside.f3s.buetow.org and
https://outside.f3s.lan.buetow.org. Namespace `services`, Deployment
`outside`: one pod, one container. The apps work without it.

## Layout

- `helm-chart/`: the site chart. `charts/outside` is the generic chart,
  vendored with `just vendor` (in `docker-image/`); `templates/` adds the
  NFS volume and the two routers; `values.yaml` pins the image.
- `docker-image/Justfile`: build from a pinned commit of the checkout,
  push, vendor.
- `../argocd-apps/services/outside.yaml`: the Argo CD Application.

## Login

One password (Secret `outside-secrets`, key `password`, not in git):
foostore `pass/outside.f3s.buetow.org.txt`, field Password. The server
throttles wrong guesses per client. To recreate the Secret:

```sh
foostore read --backend keepass --exact --raw --non-interactive --field Password -- pass/outside.f3s.buetow.org.txt |
  kubectl -n services create secret generic outside-secrets --from-file=password=/dev/stdin
```

Clients: `outside login https://outside.f3s.buetow.org`, on Android
Settings, My server.

## Storage

A static hostPath PV on NFS, created on the NFS server before the first
start: `/data/nfs/k3svolumes/outside/data`, owner 1000:1000, mode 0750, with
a `.nfs-sentinel` (mode 0644) that an init container checks
(`../docs/nfs-sentinel-initcontainer.md`). It holds `places.json`. The
image has no shell, so there is no such check while the pod runs.

## Release

1. Set `OUTSIDE_REF`, `DATE` and `REVISION` in `docker-image/Justfile`.
2. `kubectl -n infra port-forward svc/docker-registry-service 35031:5000`
   in another terminal, then `just f3s` and `just vendor`.
3. Put the tag and the printed digest into `helm-chart/values.yaml` (and a
   new chart version into `helm-chart/Chart.yaml`), commit and push; Argo CD
   syncs.

The public name is in `f3sHosts` (`gonf/frontends/data.go`): DNS, the
certificate, the relayd route and the Gogios checks come from the frontend
recipes.
