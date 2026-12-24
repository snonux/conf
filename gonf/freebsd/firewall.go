package freebsd

import (
	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/paths"
)

// Firewall manages inbound host filtering on every f-host, independently of
// relayd. The common rules trust LAN IPv4/ULA/link-local and authenticated
// WireGuard traffic; public IPv6 services are denied. See
// f3s/freebsd-hosts/pf/README.md for the approval, rollback and rollout checks.
//
// Bridge forwarding must bypass PF: re0 and tap interfaces carry the bhyve
// guests, whose firewall is managed separately. Disabling bridge/member hooks
// does not disable filtering of packets delivered to the host's IP stack.
// The host addresses moved from re0 onto the bridge vm-public in task 764;
// pf.conf still filters on both (one ruleset for either layout, see
// network.go); host-destined frames from the local
// guest can still arrive on tap0 when the guest cached the tap MAC, so
// pf.conf admits the guest's wg0 handshake on the tap group as well.
// Never use "service pf start/restart": its start flushes states. Load the
// candidate before enabling a previously disabled PF; reloads preserve states.
type Firewall struct {
	RequiresRoot
}

const pfConf = "/etc/pf.conf"

// Config installs and activates validated default-deny inbound PF on f0-f3.
func (Firewall) Config() {
	bridgeKeys := List("net.link.bridge.pfil_member", "0", "net.link.bridge.pfil_bridge", "0")
	// Loader tunables protect guests from the moment if_bridge loads; sysctl
	// persists/reconciles the same settings on running hosts and later at boot.
	boot := LoaderConf(bridgeKeys)
	bridge := Sysctls(sysctlConf, bridgeKeys, RootOwned,
		WithName("sysctl-conf-firewall"), DependsOn(boot))
	// FreeBSD 15 pfctl -nf needs PF's netlink family even for a parse-only
	// check. Loading the module does not enable PF or load a ruleset.
	module := Sh("kldload pf", Unless("kldstat", List("-q", "-m", "pf")), DependsOn(bridge))
	conf := InstallFile(pfConf, paths.FHostAsset("pf/pf.conf"), RootOwned,
		WithValidation("pfctl", List("-nf", CandidatePath)), DependsOn(module))
	reload := Sh("pfctl -f "+pfConf, OnChange(conf))
	// A disabled PF may have an unrelated or empty ruleset even when the
	// managed file is unchanged. Load it again before enabling, without -F.
	enable := Command("sh", List("-ec", "pfctl -f "+pfConf+" && pfctl -e"),
		Unless("pfctl", List("-s", "Running")), DependsOn(reload))
	rc := RcConf(List("pf_enable", "YES", "pf_rules", pfConf), DependsOn(enable))
	// The service backend owns pflog_enable; do not also write that key.
	Service("pflog", DependsOn(rc))
	// The digest of the loaded rules, from before gonf remembered a failed
	// load itself. Remove this line once every f-host had a push after
	// 2026-12-24.
	NoFile("/var/db/gonf-pf.sha256")
}
