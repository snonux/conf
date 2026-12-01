package rocky

import (
	. "github.com/snonux/gonf/api"

	"github.com/snonux/conf/gonf/paths"
	"github.com/snonux/conf/gonf/rnodes"
)

// Mesh sets up the WireGuard bits of the Rocky Pis (pi2/pi3) that
// ~/git/wireguardmeshgenerator does not own, the same way as on r0-r2
// (rnodes.WireGuard, whose steps it reuses). The generator stays the only
// owner of wg0.conf, keys and peers.
//
// The one difference is the firewall. firewalld is off on the r-nodes but
// active here, and an interface without a zone joins "public", which admits
// ssh, http, cockpit, DNS and 2222. f3s_guard does not help: it only filters
// eth0. So Zone puts wg0 in a drop-by-default zone, and Service needs Zone,
// so the tunnel never starts before its firewall exists.
//
// Register with OnCluster(cluster.NameRockyPis).
type Mesh struct {
	RequiresRoot
}

const meshZoneFile = "/etc/firewalld/zones/wgmesh.xml"

// meshZoneLoaded succeeds when the running firewalld has wg0 in wgmesh with
// the DROP target. --get-zone-of-interface also works before wg0 exists.
const meshZoneLoaded = `test "$(firewall-cmd --get-zone-of-interface=wg0 2>/dev/null)" = wgmesh &&
firewall-cmd --zone=wgmesh --list-all | grep -Eq '^[[:space:]]*target: DROP$'`

// Zone puts wg0 in a firewalld zone that drops everything except ICMP.
//
// Zone installs the zone file, checks the whole firewalld configuration and
// reloads firewalld when the file changed. A reload keeps established
// connections. The last command fails the apply, and so stops Service, when
// the running firewalld does not have wg0 in the zone, for example after an
// earlier failed reload.
func (Mesh) Zone() {
	zone := InstallFile(meshZoneFile, paths.GonfAsset("rocky", "wgmesh.xml"), RootOwned)
	reload := Command("sh", List("-ec", "firewall-cmd --check-config && firewall-cmd --reload"),
		WithName("wgmesh-reload"), OnChange(zone))
	Command("sh", List("-c", "echo 'wg0 is not in the wgmesh DROP zone' >&2; exit 1"),
		Unless("sh", List("-c", meshZoneLoaded)),
		WithName("wgmesh-loaded"), DependsOn(reload))
}

// Selinux keeps SELinux enforcing with only wireguard_t permissive, as on r0-r2.
func (Mesh) Selinux() {
	rnodes.Base{}.SelinuxWireguard()
}

// Perms keeps /etc/wireguard private without touching its content, as on r0-r2.
func (Mesh) Perms() {
	rnodes.WireGuard{}.Perms()
}

// OptsService starts the tunnel only after its firewall zone is loaded.
func (Mesh) OptsService() TaskOptions {
	return TaskOptions{Needs(Mesh.Zone, Mesh.Selinux, Mesh.Perms)}
}

// Service installs wireguard-tools and enables wg-quick@wg0 once the generator has installed wg0.conf.
func (Mesh) Service() {
	rnodes.WireGuard{}.Service()
}
