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
// The difference is the firewall. firewalld is off on the r-nodes but active
// here, and an interface without a zone joins "public", which admits ssh,
// http, cockpit, DNS and 2222. f3s_guard does not help: it only filters
// eth0. Two things keep wg0 from running unfiltered:
//   - Zone gives wg0 a drop-by-default zone, plus a policy against
//     forwarding. Service needs Zone, so gonf never starts the tunnel before
//     firewalld uses both.
//   - Bind makes systemd run the tunnel only while firewalld runs, at boot
//     and later. It does not check which rules firewalld loaded.
//
// Register with OnCluster(cluster.NameRockyPis).
type Mesh struct {
	RequiresRoot
}

const (
	meshZoneFile   = "/etc/firewalld/zones/wgmesh.xml"
	meshPolicyFile = "/etc/firewalld/policies/wgmesh-deny.xml"
	meshInSync     = "/usr/local/sbin/wgmesh-in-sync"
	meshUnitDir    = "/etc/systemd/system/wg-quick@wg0.service.d"
)

// Zone puts wg0 in a firewalld zone that drops everything except ICMP and forwards nothing.
//
// Zone installs the zone, the policy and wgmesh-in-sync, which compares both
// definitions on disk with the running firewalld. The reload depends on that
// comparison, not on a file change in this run, so a failed reload is retried
// by the next run. A second comparison fails the apply, and so stops Service,
// if they still differ. A reload keeps established connections but drops
// runtime-only firewalld changes. The guards run the script through sh, so
// a preview on a host that does not have it yet counts as out of sync
// instead of failing.
//
// The task also fails while firewalld is down. In the rocky aggregate that
// skips the later tasks on that Pi, on purpose: it must not go unnoticed.
func (Mesh) Zone() {
	EnsureDir("/usr/local/sbin", RootOwned)
	inSync := InstallFile(meshInSync, paths.GonfAsset("rocky", "wgmesh-in-sync"), RootExec)
	zone := InstallFile(meshZoneFile, paths.GonfAsset("rocky", "wgmesh.xml"), RootOwned)
	policy := InstallFile(meshPolicyFile, paths.GonfAsset("rocky", "wgmesh-deny.xml"), RootOwned)
	reload := Command("sh", List("-ec", "firewall-cmd --check-config && firewall-cmd --reload"),
		Unless("sh", List("-c", meshInSync)),
		WithName("wgmesh-reload"), DependsOn(inSync, zone, policy))
	Command("sh", List("-c", "echo 'firewalld does not use the wgmesh files; run "+meshInSync+" for the reason' >&2; exit 1"),
		Unless("sh", List("-c", meshInSync)),
		WithName("wgmesh-loaded"), DependsOn(reload))
}

// Bind lets wg-quick@wg0 run only while firewalld is running.
//
// Bind installs a drop-in with BindsTo= and After=firewalld.service. Loading
// it does not restart the tunnel. The drop-in describes what happens when
// firewalld restarts, stops or crashes.
func (Mesh) Bind() {
	EnsureDir(meshUnitDir, RootOwned)
	dropIn := InstallFile(meshUnitDir+"/10-firewalld.conf", paths.GonfAsset("rocky", "wg0-firewalld.conf"), RootOwned)
	DaemonReload(OnChange(dropIn))
}

// Selinux keeps SELinux enforcing with only wireguard_t permissive, as on r0-r2.
func (Mesh) Selinux() {
	rnodes.Base{}.SelinuxWireguard()
}

// Perms keeps /etc/wireguard private without touching its content, as on r0-r2.
func (Mesh) Perms() {
	rnodes.WireGuard{}.Perms()
}

// OptsService starts the tunnel only once its firewall rules are in use and
// systemd ties it to firewalld.
func (Mesh) OptsService() TaskOptions {
	return TaskOptions{Needs(Mesh.Zone, Mesh.Bind, Mesh.Selinux, Mesh.Perms)}
}

// Service installs wireguard-tools and enables wg-quick@wg0 once the generator has installed wg0.conf.
func (Mesh) Service() {
	rnodes.WireGuard{}.Service()
}
