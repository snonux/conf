# Loki

Log aggregation plus Grafana Alloy as a DaemonSet collecting all container
logs. Namespace `monitoring`. The ArgoCD app `argocd-apps/monitoring/loki.yaml`
is disabled (`.disabled`), and so is `alloy.yaml` (audit 2026-09-25 #16).

Nothing runs. The leftover Helm releases `loki` (chart 6.46.0, Loki 3.5.7),
`loki-ingress` and `alloy` (chart 1.5.1) owned no live workload any more,
only their release secrets and the `loki-clusterrole` ClusterRole/Binding;
they were uninstalled on 2026-12-03 (task fs4). No PV/PVC exists and
`/data/nfs/k3svolumes/loki/data` does not exist either: create it (owned
10001:10001) and `kubectl apply -f persistent-volumes.yaml` before
re-enabling.

Re-enabling means upgrading, not renaming the files back. The manifests
here (`loki.yaml.disabled` pins chart 6.6.3, `alloy.yaml.disabled` 0.3.2)
are stale:

- Loki: use the OSS chart from `grafana-community` (21.x, Loki 3.7). Never
  `grafana/loki` >= 7, which is the Enterprise Logs chart. Chart 12 renames
  `SingleBinary` to `Monolithic`, chart 20 rejects unknown top-level values
  keys.
- Alloy: chart 1.16 / Alloy 1.22; the `discovery`/`loki.write`/`otelcol`
  pipeline is still in `alloy-values.yaml` here (the Argo app's inline
  values were cut to a no-op in 4b4cde4); set `alloy.enableReporting: false`.
- Grafana is disabled too (kube-prometheus-stack `grafana.enabled=false`),
  so a log store has no UI until that comes back.

Grafana datasource: type Loki, `http://loki.monitoring.svc.cluster.local:3100`.

Historical: these recipes drove the removed deployment (fs4) and have
nothing to act on until it is re-enabled.

```sh
just status | logs-loki | logs-alloy | port-forward-loki [3100]
just sync | argocd-status | restart-loki | restart-alloy | restart
```
