# Traefik configuration

Argo application `traefik-config` owns the `kube-system/traefik`
HelmChartConfig and its forwarding/header middlewares. K3s owns the bundled
Traefik chart and Helm release; change this chart through GitOps.

The image override pins Traefik 3.8.3 by publisher digest (task uf5).
k3s v1.37.4+k3s1 bundles chart 42.4.1 and defaults to Traefik 3.8.1.
The cluster uses the Ingress and CRD providers. Its existing middlewares
need no new CRD fields. Check the [3.8 migration guide](https://doc.traefik.io/traefik/migrate/v3/)
before using new middleware or transport fields. The installed Gateway API
v1.7.0 CRDs serve TCPRoute at v1.

k3s v1.37.4+k3s1 ships klipper-helm v0.14.2-build20261207 with the
[client-side apply fix](https://github.com/k3s-io/klipper-helm/pull/151).
The bundled `gateway-api-crd` HelmChart now runs without a HelmChartConfig
override (task zs4). Before rolling back to v1.37.3, restore the es4
override with both `forceConflicts: false` and `failurePolicy: retry`.
The HelmChartConfig default of `reinstall` can delete the CRDs.

Only the TLS-terminating OpenBSD frontends at `192.168.2.110/32` and
`192.168.2.111/32` are trusted to supply forwarded headers on `web`.
LAN `websecure` trusts no client-supplied forwarded headers. Both entrypoints
delete separator aliases and the RFC `Forwarded` header. No PROXY protocol
parser is enabled. Do not broaden these trusted source ranges.

The headless Service `kube-system/traefik-pods` gives the Traefik pods'
present addresses under a name. Assistants looks them up there to tell
requests that came through Traefik; no traffic goes through it.

`web` keeps NodePort 31637 and `externalTrafficPolicy: Local`; frontend
relayd health checks choose nodes with ready local endpoints. TLS and
Prometheus configuration remain in the same HelmChartConfig.

The HelmChartConfig requests three Traefik replicas, spread across the
three r-nodes by hostname. Separate counts for each pod template revision
allow a surge during rolling updates. Check placement with
`kubectl -n kube-system get pod -l app.kubernetes.io/name=traefik -o wide`.
One ready controller per r-node keeps both relay paths available when a
node fails. Application availability also depends on ready Service endpoints.
Traefik's in-memory rate limits apply per replica.

Validate this configuration with `helm lint helm-chart`, render with
`helm template traefik-config helm-chart`, and server dry-run the result.
Before publishing an image update, pull its immutable reference on all three
nodes and verify the actual bundled chart renders only the intended change.
Argo applies HelmChartConfig; k3s's Helm controller performs the rollout.

Verify both public and LAN HTTPS routes, protected-route rejection, forged
forwarded-header rejection, TLS, metrics and unchanged service/route policy.
For rollback, restore the previous image pin through GitOps; do not rewrite
k3s's generated `traefik.yaml` or roll back application data.

Private 244 backup and acceptance receipts:
`~/.local/state/conf/244-traefik-20261108/` on Earth.
