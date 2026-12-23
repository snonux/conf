# Traefik configuration

Argo application `traefik-config` owns the `kube-system/traefik`
HelmChartConfig and its forwarding/header middlewares. K3s owns the bundled
Traefik chart and Helm release; change this chart through GitOps.

The image override selects Traefik 3.7.20 by its immutable publisher digest
(task 244 pinned 3.7.17 on 2026-11-08; lr4 moved to 3.7.20 on 2026-12-02:
BasicAuth rejects passwords over 1024 bytes, and sanitizePath resolves
`..;x`, `.;x` and `;x` segments). The existing chart remains bundled with k3s; no CRD,
entrypoint, service, port, authentication or NetworkPolicy change is needed.
k3s v1.37.3+k3s1 (task es4, 2026-12-04) bundles chart 42.4.1 with Traefik
3.7.19; the 3.7.20 pin stays, as it is still the newest 3.7 patch. Traefik
3.8 / chart 43 needs the Gateway API 1.7 CRDs (now bundled), the Traefik CRD
update and TCPRoute manifests moved from v1alpha2 to v1; take it through a
k3s release, not by overriding the chart here.

The chart also carries the `kube-system/gateway-api-crd` HelmChartConfig
(task es4): `forceConflicts: false` plus an explicit `failurePolicy: retry`
work around k3s-io/helm-controller#367, where every upgrade of that
takeOwnership chart fails on k3s v1.37.3 and the CRDs stay on the old
version. Never let its failurePolicy fall back to the CRD default
`reinstall`: reinstalling a CRD chart deletes the CRDs. Remove the file once
a k3s release ships the klipper-helm fix (k3s-io/klipper-helm#151).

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
