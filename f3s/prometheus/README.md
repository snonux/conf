# Prometheus stack

kube-prometheus-stack 96.11.0, release `prometheus`, namespace `monitoring`,
deployed by ArgoCD from `argocd-apps/monitoring/prometheus.yaml`. That
Application has two sources: the upstream chart with inline
`valuesObject`, and `f3s/prometheus/manifests/` (rules, dashboards,
scrape-config secret, Prometheus PV, NodePort). ArgoCD applies only
`manifests/`; the YAML files at this directory's top level aren't synced.

Verified 2026-12-03 (task as4, 93.1.0 → 94.4.0): Prometheus 3.16.0,
Alertmanager 0.35.1, node-exporter 1.13.1 and operator / config-reloader
0.95.2. All 43 scrape targets stayed UP with the same targets, the
Prometheus PVC stayed bound, and Gogios still read the alerts through the
read proxy. The chart's CRDs only changed their version annotation, so
ArgoCD's sync applied them; no server-side CRD apply was needed. Chart 94
stops automounting the service account token into the Alertmanager pods
(one restart). With node-exporter chart 6 the chart's own flags moved to
`defaultArgs`, so our `extraArgs` (textfile collector) no longer replaces
them. The chart's filesystem excludes now apply instead of node-exporter's
built-in ones, which adds the three small `/run/credentials/*` ramfs mounts
per r-node to `node_filesystem_*`. The stale Helm release record
(`kube-prometheus-stack-80.8.2`, last touched 2025-12-31) was deleted
(only its `sh.helm.release.v1.prometheus.*` Secrets, never
`helm uninstall`, which would delete the live objects). Manage this stack
only through its ArgoCD Application: the chart values are inline, so
`kubectl apply -f argocd-apps/monitoring/prometheus.yaml` after pushing.

The chart source uses ArgoCD's native OCI support at
`oci://ghcr.io/prometheus-community/charts/kube-prometheus-stack`, with
`path: .` and tag `96.11.0` (OCI digest
`sha256:ffcc222ba0fb7e5a634475df6b6d4636dca8a4b69b3238a355e8a0ac5dce064a`,
archive SHA-256
`ac896d7acdda6d1e90abef05eb2006720c225deeb0eff77ac204b1ae65b61e03`).
This replaced intermittent HTTP 504s from GitHub's chart release-asset URL;
no repository credential is needed for this public source. Before a chart
bump, render both versions with the inline values (`helm template
prometheus <chart.tgz> -n monitoring -f <values>`) and diff them, and run
`tests/` with `HELM_CHART` set to the new archive and `PROMTOOL` to a
promtool binary.

Before the 92 → 93 upgrade, private resource/CRD backups and an r0 etcd snapshot
were saved, and f0's atomic filesystem snapshot
`zdata/enc/nfsdata@j34-before-prometheus-93-20261108` was held with tag
`j34-prometheus-upgrade`. It is crash-consistent, not a quiesced TSDB
backup. Recovery must restore only the affected application's directories
with its writers stopped; never roll back the shared NFS dataset.

Current values worth knowing:

- Grafana is disabled (`grafana.enabled: false`): SQLite on NFS didn't
  survive restarts, and Loki/Tempo are off too. The Grafana settings stay in
  the values for when it comes back (UID 911, datasources from ConfigMap
  `grafana-datasources-all` mounted at `/etc/grafana/provisioning/datasources`,
  sidecar off). Its NFS PV/PVC (`grafana-data-pv`/`-pvc`) and the PostSync
  Grafana restart hook were removed (audit 2026-09-25 #16); the old data
  stays in `/data/nfs/k3svolumes/grafana/data`. Re-enabling needs a new PVC
  (preferably local-path, not SQLite on NFS) for `existingClaim`. Do not
  reuse the old `grafana.db`, or reset the admin password before exposing
  it: its admin password is the one leaked in public history (`a8341c5`).
- etcd and controller-manager scraped at 192.168.2.120-122 (ports 2381,
  10257). kube-proxy and kube-scheduler are off (embedded in k3s).
- k3s serves one metrics registry from apiserver, controller-manager and
  kubelet `/metrics`, so each used to repeat ~145k apiserver/etcd series
  (task pj4, 2026-11-22). The `apiserver` job owns that registry now.
  `kube-controller-manager` keeps only `process_start_time_seconds` and
  `leader_election_master_status` (its alert only needs `up`), and kubelet
  `/metrics` keeps `kubelet_*`, `volume_manager_*`, `storage_operation_*`
  and `csi_operations_*`. Per scrape that is 3 + ~3k samples instead of
  2 × ~145k, and ~455k active series drop to ~165k. The values sit inline
  in the Application, so `kubectl apply -f
  argocd-apps/monitoring/prometheus.yaml` after pushing.
- node-exporter reads the textfile collector at
  `/var/lib/node_exporter/textfile_collector` (NFS mount monitor metrics).
- Extra scrape jobs from secret `additional-scrape-configs`: node-exporter
  (FreeBSD/OpenBSD hosts), garage, pushgateway, radicale-drop,
  kubernetes-services-no-radicale.
- Storage: 10Gi PV selected by labels `type: local`, `app: prometheus`.
- NodePort 30090 (`prometheus-nodeport`) selects a read-only nginx proxy
  DaemonSet on r0/r1/r2. Only Gogios's frontend WireGuard sources and earth's
  WireGuard source may connect. Direct Prometheus stays on ClusterIP;
  its ingress policy allows the proxy and its own metric scrape.
- Shelly plug HTTPS certificates (task s44): `manifests/shelly-tls-alerts.yaml`
  alerts on what pi0/pi1's hourly `shelly-tls-probe` pushes to the
  Pushgateway (`job=shelly_tls`): warning below 60 days, critical below 14
  days (leaves and the private CA), probe failing for more than 2h, stale
  for more than 36h, or absent for 3h. Gogios shows them as
  `Prometheus: ShellyTLS*`. `tests/test_shelly_tls_alerts.py` checks every
  threshold on both sides with promtool.
- Realtek NIC resets on f0-f3 (task t74): `manifests/freebsd-nic-alerts.yaml`
  fires `FreebsdNicWatchdogReset` (warning, `component=network`) for 30
  minutes after an f-host's `re*` transmit error counter rises, which re(4)
  does once per `re0: watchdog timeout` reset. On f1 such a reset flaps
  CARP for a few seconds; history, the driver decision (in-tree re(4)) and
  the remaining options are in IQ
  `topics/infra/f3s/hosts/re0-watchdog.md`.
  `tests/test_freebsd_nic_alerts.py` checks it with promtool.
- Alertmanager routes: `component=argocd`, `component=nfs` (30m repeat),
  `component=trivy`; Watchdog to `null`. All receivers are UI-only (no
  mail/webhook).

## Operate

Task **jn3** prepares [upgrade maintenance monitoring](../docs/upgrade-maintenance.md)
for k3s release staleness and FreeBSD pending-kernel reboots. Its scripts,
crons and alert rules await review and approved deployment.

```sh
just status
just alerts                  # port-forward Prometheus to :9090
just alertmanager            # port-forward Alertmanager to :9093
just firing-alerts [node]    # read proxy over WG; default r0.wg0.wan.buetow.org
just firing-count [node]
just all-alerts [node]
just logs-prometheus
just sync; just argocd-status
just restart-prometheus; just restart-alertmanager
```

## Backfilling (test data)

Epimetheus historic imports still use the remote-write receiver
(`/api/v1/write`) and `tsdb.outOfOrderTimeWindow: 744h` (31 days).
Keep `exemplar-storage`. The admin API and unused OTLP receiver are disabled.
The proxy never forwards write/admin/lifecycle routes, even if an operator
temporarily enables one in Prometheus. Use your RBAC-authorized Kubernetes
context and a localhost-only port forward for imports:

Clean up after tests:

```sh
kubectl port-forward -n monitoring svc/prometheus-kube-prometheus-prometheus 9090:9090
# In another terminal, point Epimetheus historic mode at:
# http://127.0.0.1:9090/api/v1/write
```

Ad-hoc destructive cleanup requires separate approval and a temporary,
reviewed `enableAdminAPI: true` change in the ArgoCD values (never another
`additionalArgs` flag). Keep both policies and the proxy in place, use the
localhost port forward, then revert to `false` and verify the disabled API
after reconciliation. Do not run Epimetheus's `cleanup-benchmark-data.sh`
against production without that approval: it deletes every
`epimetheus_benchmark_*` series.

See [exposure controls and deployment acceptance](exposure.md) for the client
inventory, trusted-node limits, local checks, and staged rollout.

The Grafana datasource debugging record is in
[`docs/archive/f3s/prometheus/problem.md`](../../docs/archive/f3s/prometheus/problem.md).
