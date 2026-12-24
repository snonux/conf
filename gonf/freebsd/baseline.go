package freebsd

import (
	. "git.buetow.org/gonf/api"
)

// Baseline owns the base-system keys of /etc/rc.conf and /etc/sysctl.conf
// every f-host was installed with (f3s blog parts 2-4) plus the later fixes
// (task dk2, 2026-09-25). The files stay shared: each key is one
// WithKeyedLine, replaced in place when its value differs and appended when
// missing, and every other line (network identity, role keys, lines of other
// recipes) is left alone. The loader.conf *_load lines belong to Loader.
//
// Deliberately NOT managed here:
//   - hostname, ifconfig_*, cloned_interfaces, defaultrouter: network
//     identity, set at install time and changed since only by the journaled
//     migration helpers of the router migration and the task 764 move onto
//     vm-public (removed in task d74; layout in network.go); a wrong value
//     would cut the host off the LAN. Uplink.RcConf owns ifconfig_re0.
//   - ifconfig_<if>_alias0 (the CARP VIP): Carp.RcConf.
//   - NFS, zfskeys, zrepl, node_exporter, uptimed, apcupsd *_enable and
//     flags: NFS, ZfsKeys, Zrepl, Monitoring, Base and Apcupsd.
//   - vm_*: Bhyve.RcConf.
//   - pf_enable, pf_rules, pflog_enable: Firewall; relayd_enable: Relayd.
//   - wireguard_*, garage, dserver, shellyfans: hand-set role keys, out of
//     this task's scope.
//
// Values are the live ones of 2026-09-25. Keys that differ between hosts
// come from BaselineHost; an unset field leaves that key unmanaged on the
// host, so gonf neither adds nor removes it there.
//
// rc.conf is read at boot and at shutdown (rcshutdown_timeout is read by
// rc.shutdown), sysctl.conf at boot; the one sysctl here is also set live.
//
// Register with OnCluster(cluster.NameFreeBSD); every f-host carries a
// BaselineHost.
type Baseline struct {
	RequiresRoot
}

// BaselineHost holds the baseline keys that differ between f-hosts (host
// data, see gonf/cluster). The zero value manages none of them.
type BaselineHost struct {
	// ClearTmp manages clear_tmp_enable="YES" (wipe /tmp at boot). f0/f1
	// had it, f2/f3 never did; kept as found.
	ClearTmp bool
	// ShutdownTimeout is rcshutdown_timeout, rc.shutdown's watchdog in
	// seconds (default 90). "300" on the k3s hosts f0-f2 since 2026-06-28:
	// stopping the bhyve k3s guest can outlast 90 s, the watchdog then
	// drops to single-user and the host never powers off (f3s skill,
	// console-jetkvm-shutdown.md). f3 has none; "" leaves it unmanaged.
	ShutdownTimeout string
	// Cryptodev manages cryptodev_load="YES" in loader.conf (/dev/crypto).
	// f0-f2 load it, f3 does not; its ZFS encryption works without, since
	// ZFS brings its own crypto.
	Cryptodev bool
	// IfqMaxlen is net.link.ifqmaxlen in loader.conf, the default send queue
	// length of a network interface in packets (FreeBSD default 50). "1024"
	// on the k3s hosts f0-f2, see ifqMaxlenLine; "" leaves it unmanaged (f3
	// runs no k3s guest and barely drops).
	IfqMaxlen string
}

// baselineRcConfKeys are the rc.conf keys identical on f0-f3, in the live
// spelling. ntpd_sync_on_start="NO" is the 2026-08-09 fix: with YES, rc
// blocked ~14 min on ntpd -q before sshd started. dumpdev="AUTO" keeps the
// crash dumps the kernel panic investigation depends on.
var baselineRcConfKeys = List(
	"sshd_enable", "YES",
	"ntpd_enable", "YES",
	"ntpd_sync_on_start", "NO",
	"powerd_enable", "YES",
	"moused_nondefault_enable", "NO",
	"dumpdev", "AUTO",
	"zfs_enable", "YES",
)

// baselineSysctls are the /etc/sysctl.conf settings of every f-host.
// vfs.zfs.vdev.min_auto_ashift=12 (4K sectors for new vdevs) is the 15.1
// name of vfs.zfs.min_auto_ashift. The NFS sysctls belong to NFS.Sysctl.
var baselineSysctls = List(
	"vfs.zfs.vdev.min_auto_ashift", "12",
)

// DescRcConf returns the description for the baseline rc.conf keys.
func (Baseline) DescRcConf() string {
	return "rc.conf base keys: sshd/ntpd/powerd/zfs, ntpd_sync_on_start=NO, dumpdev, per-host clear_tmp and rcshutdown_timeout"
}

// RcConf manages the keys line by line; see the Baseline comment. Each key
// ends in "=" so no key is a prefix of another (zfs_enable= does not match
// zfskeys_enable=).
func (Baseline) RcConf() {
	EachHost(func(h BaselineHost) {
		opts := []FileOption{RootOwned, WithName("rc-conf-baseline")}
		opts = append(opts, WithShellVars(baselineRcConfKeys...))
		if h.ClearTmp {
			opts = append(opts, WithShellVar("clear_tmp_enable", "YES"))
		}
		if h.ShutdownTimeout != "" {
			opts = append(opts, WithShellVar("rcshutdown_timeout", h.ShutdownTimeout))
		}
		File(rcConf, opts...)
	})
}

// DescSysctl returns the description for the baseline sysctls.
func (Baseline) DescSysctl() string {
	return "sysctl.conf + live: vfs.zfs.vdev.min_auto_ashift=12"
}

// Sysctl writes the settings to sysctl.conf and sets a differing live value.
// min_auto_ashift only affects vdevs added later, so setting it live is
// harmless.
func (Baseline) Sysctl() {
	sysctlsPreservingIDs(baselineSysctls, func(key string) string { return "sysctl-live-" + key }, RootOwned, WithName("sysctl-conf-baseline"))
}

// Syslogd closes syslogd's network socket: nothing logs to the f-hosts remotely.
//
// The default flag -s drops remote messages but still binds UDP 514 on every
// address; -ss opens no socket at all (task ze5). syslogd is restarted only
// when the line changed.
func (Baseline) Syslogd() {
	conf := File(rcConf, WithShellVar("syslogd_flags", "-ss"), RootOwned, WithName("rc-conf-syslogd"))
	Service("syslogd", WithRestart, OnChange(conf))
}
