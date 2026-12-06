package rnodes

import (
	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/etchosts"
	"git.buetow.org/conf/gonf/fleetfiles"
	"git.buetow.org/conf/gonf/paths"
)

// Base manages the host baseline r0-r2 were installed with by hand (f3s blog
// part 4, task ok2). The values are the live ones of 2026-09-25, Rocky 9.8;
// only the file layout is cleaned up.
//
// Deliberately NOT managed here:
//   - static IP (nmcli, enp0s5 manual, gateway) and hostnamectl: bootstrap,
//     a wrong value cuts the node off. The profile's ipv4.dns still says
//     192.168.1.1, but rocky.Resolver's NetworkManager global DNS drop-in
//     (10.20.0.1, task u54) overrides it.
//   - the timezone: rocky_timezone.
//   - wg0 configs, keys, peers: ~/git/wireguardmeshgenerator; perms,
//     wireguard-tools and wg-quick@wg0 enablement: WireGuard (wireguard.go).
//
// SELinux is enforcing on r0-r2 and gonf keeps no file labels, so every task
// that writes into /etc relabels what it changed (restorecon).
//
// Register with OnCluster(cluster.NameRockyK3s).
type Base struct {
	RequiresRoot
}

const (
	etcHosts        = "/etc/hosts"
	sshdDropIn      = "/etc/ssh/sshd_config.d/00-f3s-auth.conf"
	sshdAnacondaIn  = "/etc/ssh/sshd_config.d/01-permitrootlogin.conf"
	authorizedKeysD = "/etc/ssh/authorized_keys.d"
	rootKeysFile    = authorizedKeysD + "/root"
	dracutNVMe      = "/etc/dracut.conf.d/nvme.conf"
	dracutNVMeDup   = "/etc/dracut.conf.d/lvm-nvme.conf"
	lvmConf         = "/etc/lvm/lvm.conf"
	baseAssetsPath  = "base/"
	wireGuardDomain = "wireguard_t"
)

// Hosts merges accepted fleet names, retaining registry loopback and local rows.
func (Base) Hosts() {
	data := etchosts.TemplateData()
	fleetfiles.MergeHosts(append(data.LAN, data.WireGuard...))
}

// SSHD installs the sshd auth drop-in (root by key, no passwords), validated
// with sshd -t; reloads sshd on change.
//
// SSHD owns the login policy in a drop-in that sorts before every other one
// (sshd keeps the first value per keyword). It keeps the live policy:
// PermitRootLogin yes (gonf and ops log in as root with a key),
// PasswordAuthentication no, KbdInteractiveAuthentication no.
//
// The drop-in also adds /etc/ssh/authorized_keys.d/%u after root's hand-kept
// .ssh/authorized_keys: gonf installs restricted keys there from
// f3s/r-nodes/base/authorized_keys.root (public keys only; today zen's
// forward-only Kubernetes API tunnel, f3s/kube-access). The key file goes in
// first, so sshd never names a file that is missing; both stay root-owned
// and world-readable, as StrictModes requires, and are relabeled.
//
// The candidate must pass "sshd -t" on its own, and the full config again
// before sshd is reloaded: a broken config would lock gonf out. A reload keeps
// open sessions. The Anaconda 01-permitrootlogin.conf (r0 only, PermitRootLogin
// yes) is shadowed by the drop-in and removed.
func (Base) SSHD() {
	EnsureDir(authorizedKeysD, RootOwned)
	keys := InstallFile(rootKeysFile, paths.RNodeAsset(baseAssetsPath+"authorized_keys.root"), RootOwned)
	keysLabeled := Sh("restorecon -R "+authorizedKeysD, OnChange(keys))
	dropIn := InstallFile(sshdDropIn, paths.RNodeAsset(baseAssetsPath+"sshd-00-auth.conf"),
		RootPrivate, WithValidation("/usr/sbin/sshd", List("-t", "-f", CandidatePath)),
		DependsOn(keysLabeled))
	anaconda := NoFile(sshdAnacondaIn, DependsOn(dropIn))
	relabeled := relabel(sshdDropIn, dropIn)
	Command("sh", List("-c", "/usr/sbin/sshd -t && systemctl reload sshd"),
		OnChange(dropIn, anaconda), DependsOn(relabeled))
}

// Nvme keeps the NVMe initramfs drivers (dracut, rebuilt only on change, no
// reboot) and lvm.conf use_devicesfile = 0.
//
// Nvme keeps the two prerequisites of the NVMe-emulated bhyve disk (f3s
// blog part 4): the nvme drivers in every initramfs, and LVM scanning all
// devices, since the PV moved from /dev/vda to /dev/nvme0n1.
//
// r1 had the dracut lines in two files (nvme.conf without hostonly=no plus
// lvm-nvme.conf with both lines); nvme.conf now holds both and lvm-nvme.conf
// goes. Only a changed dracut file rebuilds the initramfs, for every
// installed kernel (--regenerate-all, a plain -f would only rebuild the
// running one). Nothing reboots: the nightly power cycle boots the new
// image. With hostonly=no dracut does not copy lvm.conf into the initramfs,
// so an lvm.conf change needs no rebuild.
//
// lvm.conf is shared with the distro: gonf owns only the use_devicesfile
// line. The keyed line is written unindented; lvm.conf does not care.
func (Base) Nvme() {
	conf := InstallFile(dracutNVMe, paths.RNodeAsset(baseAssetsPath+"dracut-nvme.conf"),
		RootOwned)
	dup := NoFile(dracutNVMeDup)
	relabel(dracutNVMe, conf)
	Sh("dracut -f --regenerate-all", OnChange(conf, dup))

	lvm := File(lvmConf,
		WithKeyedLine("use_devicesfile =", "use_devicesfile = 0"),
		RootOwned)
	relabel(lvmConf, lvm)
}

// SelinuxWireguard keeps SELinux enforcing with only wireguard_t permissive
// (semanage permissive -a).
//
// SelinuxWireguard marks the wireguard_t domain permissive, the one local
// SELinux customization found on r0-r2 (set by hand with the WireGuard setup).
// semanage comes with policycoreutils-python-utils. The command only runs
// when wireguard_t is not listed yet; the rest of the policy stays enforcing.
func (Base) SelinuxWireguard() {
	pkg := Package("policycoreutils-python-utils")
	Command("semanage", List("permissive", "-a", wireGuardDomain),
		Unless("sh", List("-c", "semanage permissive -l | grep -Eq '^"+wireGuardDomain+"[[:space:]]*$'")),
		DependsOn(pkg))
}

// FirewalldOff keeps firewalld stopped and disabled alongside the separate source guard.
//
// FirewalldOff keeps firewalld stopped and disabled, the decision of task
// tj2 about kube-proxy/flannel coexistence still applies, but its LAN-only
// exposure assumption was disproved by public IPv6 (sm3). The dedicated
// f3s_guard nft table is staged separately with rnodes_firewall_stage; see
// f3s/docs/linux-source-firewall.md for approval and guarded activation.
// The firewalld package stays installed.
func (Base) FirewalldOff() {
	NoService("firewalld")
}

// relabel restores the SELinux label of path after changed rewrote it. gonf
// writes a new file and renames it into place, so it would otherwise carry
// the directory's default type (etc_t for /etc/hosts instead of
// net_conf_t).
func relabel(path string, changed Resource) Resource {
	return Sh("restorecon "+path, OnChange(changed))
}
