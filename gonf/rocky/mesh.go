package rocky

import (
	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/paths"
	"git.buetow.org/conf/gonf/rnodes"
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
//     forwarding (except DNATed packets, see Bind). Service needs Zone, so
//     gonf never starts the tunnel before firewalld uses both.
//   - Bind makes systemd run the tunnel only while firewalld runs, and start
//     it only after wg0-firewall has loaded its own forward block and found
//     wg0's firewalld rules live.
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
	meshFirewall   = "/usr/local/sbin/wg0-firewall"
	// meshConf is installed by wireguardmeshgenerator; without it the tunnel cannot start.
	meshConf = "/etc/wireguard/wg0.conf"
)

// meshUnitLoaded succeeds when systemd uses the drop-in as it is on disk.
const meshUnitLoaded = `test "$(systemctl show -p NeedDaemonReload --value wg-quick@wg0)" = no &&
systemctl show -p BindsTo --value wg-quick@wg0 | grep -qw firewalld.service &&
systemctl show -p ExecStartPre --value wg-quick@wg0 | grep -q '/usr/local/sbin/wg0-firewall start'`

// Zone puts wg0 in a firewalld zone that drops everything except ICMP, the frontends' status reads and their motionEye requests to pi2, with a policy against forwarding.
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

// OptsBind records Zone first: wg0-firewall check needs its rules.
func (Mesh) OptsBind() TaskOptions {
	return TaskOptions{Needs(Mesh.Zone)}
}

// Bind blocks all forwarding from wg0 and lets the tunnel run only with its firewall.
//
// Bind installs wg0-firewall and a drop-in with BindsTo= and
// After=firewalld.service that runs "wg0-firewall start" before each tunnel
// start. Both reloads below depend on the live state, not on a file change,
// so one that failed is retried by the next run. The block is also loaded
// now, because a running tunnel would only get it at its next start. Neither
// step restarts the tunnel. The drop-in describes what happens when firewalld
// restarts, stops or crashes.
func (Mesh) Bind() {
	// wireguard-tools ships wg-quick@.service. Without that unit, systemd
	// ignores the drop-in, so the unit check below would fail on every run
	// of a first install. Mesh.Service declares the package too.
	tools := Package("wireguard-tools")
	EnsureDir("/usr/local/sbin", RootOwned)
	firewall := InstallFile(meshFirewall, paths.GonfAsset("rocky", "wg0-firewall"), RootExec)
	EnsureDir(meshUnitDir, RootOwned)
	dropIn := InstallFile(meshUnitDir+"/10-firewalld.conf", paths.GonfAsset("rocky", "wg0-firewalld.conf"), RootOwned)
	Command("sh", List("-c", meshFirewall+" load && "+meshFirewall+" check"),
		Unless("sh", List("-c", meshFirewall+" check")),
		WithName("wg0-forward-block"), DependsOn(firewall))
	Command("sh", List("-ec", "systemctl daemon-reload\n"+meshUnitLoaded),
		Unless("sh", List("-c", meshUnitLoaded)),
		WithName("wg0-unit-reload"), DependsOn(tools, firewall, dropIn))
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
