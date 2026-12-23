package freebsd

import (
	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/paths"
)

// Monitoring manages what Prometheus scrapes from the f-hosts
// (f3s-observability skill, references/freebsd.md; the scrape targets live in
// f3s/prometheus/additional-scrape-configs.yaml): node_exporter, bound to the
// host's WireGuard address, and the ZFS pool/dataset metrics its textfile
// collector exposes. Until 2026-09-25 all of it was hand-made (blog part 8)
// and had drifted (task kk2):
//   - rc.conf set only node_exporter_args="--web.listen-address=<wg0>:9100".
//     The port's rc.d script always passes its own --web.listen-address
//     (node_exporter_listen_address, default ":9100") as well, so every
//     node_exporter also listened on all interfaces, the LAN included. The
//     listen address now goes into node_exporter_listen_address and the args
//     are empty, which leaves only the wg0 socket.
//   - zfs_pool_metrics.sh was in no repository, owned by paul, and missing on
//     f3 (whose zroot had no pool metrics at all). It is now installed
//     root-owned on all four from f3s/freebsd-hosts/node-exporter/.
//
// Register with OnCluster(cluster.NameFreeBSD); every f-host carries a
// NodeExporterHost.
type Monitoring struct {
	RequiresRoot
}

// NodeExporterHost is a FreeBSD host's node_exporter setting (host data, see
// gonf/cluster).
type NodeExporterHost struct {
	// ListenAddress is the "ip:port" node_exporter binds: the host's wg0
	// address, where Prometheus scrapes it.
	ListenAddress string
}

const (
	// nodeExporterTextfileDir is the port's default textfile directory, set
	// explicitly so the script and the exporter provably agree.
	nodeExporterTextfileDir = "/var/tmp/node_exporter"
	zfsMetricsScript        = "/usr/local/bin/zfs_pool_metrics.sh"
	// zfsMetricsCommand is the hand-added root crontab line of f0-f2 byte for
	// byte, so CronAt adopts it there.
	zfsMetricsCommand = zfsMetricsScript + " >/dev/null 2>&1"
)

// Package installs node_exporter.
func (Monitoring) Package() {
	Packages("node_exporter")
}

// DescNodeExporter returns the description for the node_exporter service.
func (Monitoring) DescNodeExporter() string {
	return "rc.conf node_exporter keys (wg0 listen address, textfile dir); enable, run, restart on change"
}

// OptsNodeExporter records the package (and its rc.d script) first.
func (Monitoring) OptsNodeExporter() TaskOptions {
	return TaskOptions{Needs(Monitoring.Package)}
}

// NodeExporter owns the node_exporter_* rc.conf lines via WithKeyedLine
// (the rest of rc.conf is shared with other tasks, hence WithName), the
// textfile directory (as the rc.d start_precmd creates it: nobody, 1755),
// and keeps the service enabled and running. It restarts only when one of
// its rc.conf lines changed.
func (Monitoring) NodeExporter() {
	EachHost(func(h NodeExporterHost) {
		conf := File(rcConf, WithName("rc.conf node_exporter"), RootOwned,
			WithShellVars(
				"node_exporter_listen_address", h.ListenAddress,
				"node_exporter_textfile_dir", nodeExporterTextfileDir,
				"node_exporter_args", ""))
		EnsureDir(nodeExporterTextfileDir, Perm(0o1755, "nobody:nobody"))
		Service("node_exporter", WithRestart, OnChange(conf))
	})
}

// DescZFSMetrics returns the description for the ZFS textfile metrics.
func (Monitoring) DescZFSMetrics() string {
	return "Install " + zfsMetricsScript + " (ZFS pool/dataset textfile metrics) and its every-minute root cron job"
}

// OptsZFSMetrics records the textfile directory first.
func (Monitoring) OptsZFSMetrics() TaskOptions {
	return TaskOptions{Needs(Monitoring.NodeExporter)}
}

// ZFSMetrics installs the script root-owned (it runs as root from cron) and
// schedules it every minute; the script itself publishes atomically into the
// textfile directory, where node_exporter reads it on each scrape.
func (Monitoring) ZFSMetrics() {
	script := InstallFile(zfsMetricsScript, paths.FHostAsset("node-exporter/zfs_pool_metrics.sh"),
		RootExec)
	CronAt("zfs-pool-metrics", "* * * * *", zfsMetricsCommand, DependsOn(script))
}

// OptsSMART records the textfile directory first.
func (Monitoring) OptsSMART() TaskOptions {
	return TaskOptions{Needs(Monitoring.NodeExporter)}
}

// SMART installs smartmontools and an hourly job that exports the disks' SMART health and error counters.
//
// Until 2026-12-23 nothing watched the disks: f2's ada1 logged CRC errors that
// only the kernel log showed (task ye5). The alerts are in
// f3s/prometheus/manifests/disk-alerts.yaml.
func (Monitoring) SMART() {
	pkg := Packages("smartmontools")
	script := InstallFile("/usr/local/bin/smart_metrics.sh",
		paths.FHostAsset("node-exporter/smart_metrics.sh"), RootExec, DependsOn(pkg))
	CronAt("smart-metrics", "17 * * * *", "/usr/local/bin/smart_metrics.sh", DependsOn(script))
}

// OptsLink records the textfile directory first.
func (Monitoring) OptsLink() TaskOptions {
	return TaskOptions{Needs(Monitoring.NodeExporter)}
}

// Link exports the negotiated speed of the LAN port every minute.
//
// The alert is in f3s/prometheus/manifests/link-alerts.yaml.
func (Monitoring) Link() {
	script := InstallFile("/usr/local/bin/link_metrics.sh",
		paths.FHostAsset("node-exporter/link_metrics.sh"), RootExec)
	CronAt("link-metrics", "* * * * *", "/usr/local/bin/link_metrics.sh", DependsOn(script))
}

// OptsKernelRebootMetrics records the textfile collector before kernel monitoring.
func (Monitoring) OptsKernelRebootMetrics() TaskOptions {
	return TaskOptions{Needs(Monitoring.NodeExporter)}
}

// KernelRebootMetrics installs a read-only pending-kernel check and five-minute cron.
func (Monitoring) KernelRebootMetrics() {
	EnsureDir("/usr/local/bin", RootOwned)
	script := InstallFile("/usr/local/bin/kernel-reboot-metrics.sh",
		paths.FHostAsset("node-exporter/kernel-reboot-metrics.sh"), RootExec)
	CronAt("kernel-reboot-metrics", "*/5 * * * *",
		"/usr/local/bin/kernel-reboot-metrics.sh", DependsOn(script))
}
