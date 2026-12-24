// Package hostfirewall stages the source firewall shared by Rocky nodes and Pis.
package hostfirewall

import (
	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/paths"
)

// Profile describes the common ingress path of one host group.
// EnableWireGuard is explicit because serialized template numbers retain
// their text representation; numeric zero is not a boolean false there.
type Profile struct {
	Interface       string
	EnableWireGuard bool
	WireGuardPort   uint16
	// Rules optionally selects a group-owned candidate instead of the template.
	Rules string
	// Extra is inserted by templates that support it (the Pi-hole guard):
	// host-local rules from gonf secrets, empty for most hosts.
	Extra string
}

// Stage installs candidates and the guarded activation helper. It neither loads
// rules nor enables the boot service: approval and one-host verification come
// first, as described in f3s/docs/linux-source-firewall.md.
func Stage(profile Profile) {
	source := profile.Rules
	if source == "" {
		source = paths.GonfAsset("hostfirewall", "candidate.nft.tmpl")
	}
	EnsureDir("/etc/f3s-firewall", RootPrivate)
	InstallFile("/etc/f3s-firewall/candidate.nft", source, RootPrivate, WithTemplateData(profile),
		WithValidation("/usr/sbin/nft", List("-c", "-f", CandidatePath)))
	Script("/usr/local/sbin/f3s-firewall", paths.GonfAsset("hostfirewall", "f3s-firewall"))
	SystemdUnits(UnitFile(paths.GonfAsset("hostfirewall", "f3s-firewall.service")))
}
