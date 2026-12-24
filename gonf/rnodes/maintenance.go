// Package rnodes declares Rocky k3s-node maintenance tasks.
package rnodes

import (
	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/paths"
)

// Maintenance carries the root-only r-node maintenance tasks. Register it
// with OnCluster(cluster.NameRockyK3s) so every task applies on r0, r1, and
// r2 only.
type Maintenance struct {
	RequiresRoot
}

// NFSMountMonitor installs and enables the r-node NFS mount monitor.
//
// NFSMountMonitor installs the health check, its systemd units, and the
// shutdown ordering helpers. Every changed file reloads systemd once and
// restarts the timer once; the marker and drain services still converge to
// enabled and active on every run.
func (Maintenance) NFSMountMonitor() {
	asset := func(name string) string { return paths.RNodeAsset("nfs-mount-monitor/" + name) }

	EnsureDir("/var/lib/nfs-mount-monitor", RootPrivate)
	EnsureDir("/var/lib/node_exporter", RootOwned)
	EnsureDir("/var/lib/node_exporter/textfile_collector", RootOwned)
	SystemdUnits(
		FanIn(
			Script("/usr/local/bin/check-nfs-mount.sh", asset("check-nfs-mount.sh")),
			Script("/usr/local/bin/k3s-nfs-drain.sh", asset("k3s-nfs-drain.sh")),
			InstallFile("/etc/default/nfs-mount-monitor", asset("nfs-mount-monitor.default"), RootOwned)),
		UnitFile(asset("nfs-mount-monitor.service")),
		UnitFile(asset("nfs-mount-monitor.timer")),
		UnitFile(asset("nfs-shutdown-marker.service")),
		UnitFile(asset("k3s-nfs-drain.service")),
		UnitFileAs("data-nfs-k3svolumes.mount.d/10-stunnel-ordering.conf", asset("nfs-stunnel-ordering.conf")),
		UnitFileAs("k3s.service.d/10-nfs-ordering.conf", asset("k3s-nfs-ordering.conf")),
		ActivateTimer("nfs-mount-monitor", WithRestart),
		ActivateServices(List("nfs-shutdown-marker", "k3s-nfs-drain")),
	)
}

// PersistentJournal enables bounded persistent systemd journals on r-nodes.
//
// PersistentJournal creates persistent journal storage and installs its
// journald drop-in. A changed drop-in creates journal state and restarts
// journald, then the runtime journal is flushed to /var/log/journal. The
// flush is gated on the drop-in like the restart: once storage is
// persistent, journald writes there itself (systemd-journal-flush at boot),
// so an every-run flush did nothing but keep the rnodes preview from ever
// reaching 0 would-change.
func (Maintenance) PersistentJournal() {
	EnsureDir("/etc/systemd/journald.conf.d", RootOwned)
	EnsureDir("/var/log/journal", Perm(0o2755, "root:systemd-journal"))

	dropIn := InstallFile("/etc/systemd/journald.conf.d/10-persistent.conf",
		paths.RNodeAsset("journald-persistent.conf"),
		RootOwned)
	tmpfiles := Sh("systemd-tmpfiles --create --prefix /var/log/journal", OnChange(dropIn))
	journald := Sh("systemctl restart systemd-journald", OnChange(dropIn))
	Sh("journalctl --flush", OnChange(dropIn), DependsOn(tmpfiles, journald))
}

// nfsUnderlyingCheck runs its argument against the directory the NFS mount
// covers, reached through a private bind mount of / (the mount itself hides
// it). $U is that directory; the bind mount is removed afterwards.
func nfsUnderlyingCheck(body string) string {
	return `set -e; B=$(mktemp -d /run/nfsunder.XXXXXX); mount --bind / "$B"; ` +
		`U="$B/data/nfs/k3svolumes"; trap 'umount "$B"; rmdir "$B"' EXIT; ` + body
}

// NFSMountpointGuard makes the empty directory under the NFS mount immutable
// (no local writes when NFS is absent).
//
// NFSMountpointGuard sets chattr +i on the empty directory under
// /data/nfs/k3svolumes. Pods whose hostPath PVs point into the NFS mount used
// to start while it was missing (boot races, repair windows) and wrote to the
// node's root disk instead: fresh Postgres clusters, Valkey dumps, app config,
// 94-429 MB per node, removed on 2026-09-25. With the directory immutable,
// such a pod fails to start until NFS is back, and mounting over the
// directory still works.
//
// It only acts on an empty directory: leftover content means a pod already
// wrote locally, which needs a human to look at it, so the guard stays false
// and the task keeps reporting a pending change.
func (Maintenance) NFSMountpointGuard() {
	Command("sh", List("-c", nfsUnderlyingCheck(
		`[ -z "$(ls -A "$U")" ] && chattr +i "$U"`)),
		OnlyIf("sh", List("-c", nfsUnderlyingCheck(
			`! lsattr -d "$U" | cut -d' ' -f1 | grep -q i`))))
}

// ImageGC installs the k3s kubelet image-GC drop-in (collect at 70% disk,
// down to 60%).
//
// ImageGC installs /etc/rancher/k3s/config.yaml.d/50-image-gc.yaml. It does
// not restart k3s: this task runs on r0-r2 in parallel, and restarting all
// three control-plane members at once would drop etcd quorum. The r-VMs
// reboot with the next f-host power cycle, which has no schedule; restart k3s
// by hand, one node at a time, to apply it sooner.
func (Maintenance) ImageGC() {
	EnsureDir("/etc/rancher/k3s/config.yaml.d", RootOwned)
	InstallFile("/etc/rancher/k3s/config.yaml.d/50-image-gc.yaml",
		paths.RNodeAsset("k3s-image-gc.yaml"), RootPrivate)
}

// Seccomp installs the seccomp profile the browser pod of assistants runs
// under on r0-r2, where the pod may be scheduled.
//
// Seccomp installs /var/lib/kubelet/seccomp/profiles/assistants-browser.json.
// The kubelet reads a Localhost profile when a container starts, so nothing is
// restarted; until the file is on a node, a pod that asks for it is refused
// there. The file is the one of the assistants release
// (deploy/seccomp/assistants-browser.json): f3s/assistants/docker-image's
// vendor recipe copies it next to the vendored chart.
func (Maintenance) Seccomp() {
	EnsureDir("/var/lib/kubelet/seccomp/profiles", RootOwned)
	InstallFile("/var/lib/kubelet/seccomp/profiles/assistants-browser.json",
		paths.RNodeAsset("assistants-browser.json"), RootOwned)
}

// RetiredNFSCron removes the legacy per-minute check-nfs-mount.sh root cron
// line (the timer runs it).
//
// RetiredNFSCron removes the hand-added root crontab line that ran
// check-nfs-mount.sh every minute on top of nfs-mount-monitor.timer (found
// 2026-09-25): two schedulers for one repair script, with a log file
// (/var/log/nfs-mount-check.log) that was never rotated.
func (Maintenance) RetiredNFSCron() {
	const log = "/var/log/nfs-mount-check.log"
	NoCron("check-nfs-mount", WithLegacyCommand("/usr/local/bin/check-nfs-mount.sh >> "+log+" 2>&1"))
	NoFile(log)
}
