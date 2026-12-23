package rnodes

import (
	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/paths"
)

// K3s manages the k3s server configuration files on r0-r2 (task pk2), NOT
// the k3s install: the binary, its version and the systemd unit (ExecStart
// with --cluster-init on r0, --server https://r0.wg0.wan.buetow.org:6443 on
// r1/r2, --tls-san=rN.wg0.wan.buetow.org) come from get.k3s.io and the
// upgrade procedure (f3s-k3s skill, install.md "Upgrading k3s"). The
// installer leaves config.yaml, config.yaml.d/ and registries.yaml alone, so
// gonf and an upgrade do not fight over them.
//
// The join token (K3S_TOKEN in /etc/systemd/system/k3s.service.env) is a
// secret and is not in config.yaml; gonf does not touch it.
//
// config.yaml.d/50-image-gc.yaml is Maintenance.ImageGC (rnodes_image_gc);
// its "kubelet-arg+" appends, so it coexists with this config.yaml.
// config.yaml.d/60-flannel-iface.yaml is K3s.FlannelIface and
// 60-servicelb.yaml is K3s.ServiceLBImage; neither key is in config.yaml.
//
// Nothing here restarts k3s. k3s reads these files only at start, and the
// three control-plane members deploy in parallel: restarting all of them at
// once drops etcd quorum. A change applies at the next boot (the r-VMs go
// down whenever someone powers the f-hosts off, on no schedule) or by a manual rolling restart,
// one node at a time: systemctl restart k3s on one node, wait until it is
// Ready, etcd has a leader (curl -s 127.0.0.1:2381/metrics | grep
// etcd_server_has_leader) and all pods run, then the next node.
//
// Register with OnCluster(cluster.NameRockyK3s).
type K3s struct {
	RequiresRoot
}

// K3sNode is the per-host k3s server data, attached with WithData in
// cluster.Register(). IP is the node's WireGuard (wg0) address, used for
// both node-ip and advertise-address so all control-plane and etcd traffic
// stays on the mesh.
type K3sNode struct {
	IP string
}

const (
	k3sConfigDir    = "/etc/rancher/k3s"
	k3sConfig       = k3sConfigDir + "/config.yaml"
	k3sDropInDir    = k3sConfigDir + "/config.yaml.d"
	k3sRegistries   = k3sConfigDir + "/registries.yaml"
	k3sAssetsPath   = "k3s/"
	k3sManifests    = "/var/lib/rancher/k3s/server/manifests"
	k3sVersionCheck = "/usr/bin/timeout -k 5s 30s /usr/local/sbin/k3s-version-metrics"
)

// Config renders /etc/rancher/k3s/config.yaml (etcd metrics, event-ttl,
// controller-manager bind, wg0 node-ip/advertise-address); no k3s restart.
//
// Config renders config.yaml from f3s/r-nodes/k3s/config.yaml.tmpl, byte for
// byte the hand-made files of 2026-09-25 (f3s blog parts 7 and 8):
//   - etcd-expose-metrics and kube-controller-manager bind-address=0.0.0.0
//     let Prometheus scrape etcd and the controller manager;
//   - event-ttl=1h keeps etcd small;
//   - node-ip / advertise-address pin the node to its wg0 address.
//
// The file carries no header comment on purpose, so the live files adopt
// without a change. Mode 0644 as found (no secrets in it).
func (K3s) Config() {
	EnsureDir(k3sConfigDir, RootOwned)
	EachHost(func(n K3sNode) {
		InstallFile(k3sConfig, paths.RNodeAsset(k3sAssetsPath+"config.yaml.tmpl"),
			WithTemplateData(n), RootOwned)
	})
}

// Registries installs /etc/rancher/k3s/registries.yaml
// (registry.lan.buetow.org:30001 -> http://localhost:30001); no k3s restart.
//
// Registries installs the containerd mirror for the in-cluster registry
// (f3s/registry): images are named registry.lan.buetow.org:30001/..., and
// every node dials its own NodePort over plain HTTP at localhost:30001, so
// pulls need neither DNS nor TLS. Identical on r0-r2.
func (K3s) Registries() {
	EnsureDir(k3sConfigDir, RootOwned)
	InstallFile(k3sRegistries, paths.RNodeAsset(k3sAssetsPath+"registries.yaml"),
		RootOwned)
}

// FlannelIface installs config.yaml.d/60-flannel-iface.yaml (flannel-iface:
// enp0s5) and removes its predecessor 60-network-migration.yaml; no k3s restart.
//
// FlannelIface adopts the drop-in that n14's network-migration helper wrote on
// r0-r2. The helper went in task c74 and left the file without an owner
// (task 484). The key and value are the same, only the name and a header
// comment change, so the running k3s and the next start see the same flannel
// interface and no restart is needed. The new file goes in before the old one
// is removed: in between both carry the same key, never neither.
//
// The interface is a constant, not per-host data: all three r-VMs are bhyve
// guests whose LAN NIC is enp0s5. Mode 0600 as found.
func (K3s) FlannelIface() {
	EnsureDir(k3sConfigDir, RootOwned)
	EnsureDir(k3sDropInDir, RootOwned)
	dropIn := InstallFile(k3sDropInDir+"/60-flannel-iface.yaml",
		paths.RNodeAsset(k3sAssetsPath+"60-flannel-iface.yaml"), RootPrivate)
	NoFile(k3sDropInDir+"/60-network-migration.yaml", DependsOn(dropIn))
}

// ServiceLBImage installs the cloud-provider image override without restarting k3s.
//
// ServiceLBImage preserves the current cloud-provider defaults and changes only
// the generated ServiceLB containers' image. The supported extra CCM argument
// selects our separate JSON config instead of editing k3s's generated file or
// DaemonSets. Apply with serial k3s restarts; never restart all etcd members.
func (K3s) ServiceLBImage() {
	EnsureDir(k3sConfigDir, RootOwned)
	EnsureDir(k3sDropInDir, RootOwned)
	InstallFile(k3sConfigDir+"/servicelb-cloud-config.json",
		paths.RNodeAsset(k3sAssetsPath+"servicelb-cloud-config.json"), RootPrivate)
	InstallFile(k3sDropInDir+"/60-servicelb.yaml",
		paths.RNodeAsset(k3sAssetsPath+"60-servicelb.yaml"), RootPrivate)
}

// CoreDNSPrepare retains the bundled DNS resources while suppressing their manifest.
//
// CoreDNSPrepare uses k3s's supported .skip mechanism, which does not uninstall
// existing resources. Stage this on every server before deploying CoreDNS.
func (K3s) CoreDNSPrepare() {
	EnsureDir(k3sManifests, RootPrivate)
	File(k3sManifests+"/coredns.yaml.skip",
		WithContent("# CoreDNS is managed by conf-coredns.yaml.\n"), RootPrivate)
}

func (K3s) OptsCoreDNS() TaskOptions {
	return TaskOptions{Needs(K3s.CoreDNSPrepare)}
}

// CoreDNS deploys the managed DNS AddOn with its pinned image and original DNS settings.
//
// CoreDNS leaves k3s in charge of applying the AddOn and updating NodeHosts.
// The tracked manifest preserves the bundle's resources; maxUnavailable=0
// keeps the single old DNS replica until its replacement is ready.
//
// k3s's apply adopts a bundled object only when creating it returns
// AlreadyExists. The kube-dns Service fails earlier, because its fixed
// ClusterIP is already allocated, so a cluster that first ran the bundled
// AddOn needs a one-time relabel of the Service's objectset hash to
// conf-coredns's value (task m54, see the k3s README). k3s then maintains it.
func (K3s) CoreDNS() {
	EnsureDir(k3sManifests, RootPrivate)
	InstallFile(k3sManifests+"/conf-coredns.yaml",
		paths.RNodeAsset(k3sAssetsPath+"conf-coredns.yaml"), RootPrivate)
}

// MetricsServerPrepare retains metrics resources while suppressing the bundled deployment.
//
// MetricsServerPrepare skips only the deployment manifest; the remaining
// packaged RBAC, Service and APIService stay managed by k3s. Stage all servers
// before activating the identical managed replacement manifest.
func (K3s) MetricsServerPrepare() {
	EnsureDir(k3sManifests+"/metrics-server", RootPrivate)
	File(k3sManifests+"/metrics-server/metrics-server-deployment.yaml.skip",
		WithContent("# Deployment is managed by conf-metrics-server.yaml.\n"), RootPrivate)
}

func (K3s) OptsMetricsServer() TaskOptions {
	return TaskOptions{Needs(K3s.MetricsServerPrepare)}
}

// MetricsServer deploys the pinned metrics AddOn with unchanged TLS and permissions.
//
// MetricsServer changes the image and retains the old replica until the new
// one is Ready. It preserves the package's arguments, nonroot user, kubelet
// certificate validation and API aggregation resources.
func (K3s) MetricsServer() {
	EnsureDir(k3sManifests, RootPrivate)
	InstallFile(k3sManifests+"/conf-metrics-server.yaml",
		paths.RNodeAsset(k3sAssetsPath+"conf-metrics-server.yaml"), RootPrivate)
}

// VersionMonitor installs an hourly read-only release-channel check and textfile metrics.
func (K3s) VersionMonitor() {
	python := Package("python3")
	EnsureDir("/usr/local/sbin", RootOwned)
	EnsureDir("/var/lib/node_exporter", RootOwned)
	EnsureDir("/var/lib/node_exporter/textfile_collector", RootOwned)
	script := InstallFile("/usr/local/sbin/k3s-version-metrics",
		paths.RNodeAsset(k3sAssetsPath+"k3s-version-metrics.py"), RootExec)
	Sh(k3sVersionCheck, OnChange(script), DependsOn(python))
	CronAt("k3s-version-metrics", "17 * * * *",
		k3sVersionCheck, DependsOn(python, script))
}
