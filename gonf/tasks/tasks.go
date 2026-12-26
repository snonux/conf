// Package tasks wires recipe groups into the gonf CLI composition root.
package tasks

import (
	"git.buetow.org/conf/gonf/camera"
	"git.buetow.org/conf/gonf/cluster"
	"git.buetow.org/conf/gonf/dtail"
	"git.buetow.org/conf/gonf/freebsd"
	"git.buetow.org/conf/gonf/frontends"
	"git.buetow.org/conf/gonf/garage"
	"git.buetow.org/conf/gonf/motioneye"
	"git.buetow.org/conf/gonf/netbsd"
	"git.buetow.org/conf/gonf/openbsd"
	"git.buetow.org/conf/gonf/pihole"
	"git.buetow.org/conf/gonf/rnodes"
	"git.buetow.org/conf/gonf/rocky"
	"git.buetow.org/conf/gonf/triggerfish"
	"git.buetow.org/conf/gonf/wireguard"
	"git.buetow.org/conf/gonf/workstation"
	. "git.buetow.org/gonf/api"
)

// Register makes every current recipe group and its deployment aggregate
// available to the CLI. New recipe groups (Rex, the former engine, was
// retired in conf task v42) join this composition root rather than
// extending main directly.
//
// OnCluster binds each group to its cluster (for EachHost) and guards every
// task to that cluster's hosts, so the task bodies need no hostname wrapper.
// RegisterOnCluster does the same for structs whose default prefix
// (package_type_) is their task prefix; RegisterMethods with WithPrefix
// keeps the prefixes that differ from it.
func Register() {
	workstation.Register()
	RegisterMethods(triggerfish.Base{}, WithPrefix("triggerfish_"), OnCluster(cluster.NameTriggerfish))
	RegisterOnCluster(cluster.NameTriggerfish, triggerfish.Unattended{})
	RegisterMethods(triggerfish.Profiles{}, WithPrefix("triggerfish_profiles_"), OnCluster(cluster.NameTriggerfish))
	RegisterMethods(triggerfish.Rollback{}, WithPrefix("triggerfish_rollback_"), OnCluster(cluster.NameTriggerfish))
	RegisterMethods(triggerfish.NAT66{}, WithPrefix("triggerfish_nat66_"), OnCluster(cluster.NameTriggerfish))
	// Controller remaster/copy stay off the cluster: they run on the laptop.
	RegisterMethods(triggerfish.VMImage{}, WithPrefix("triggerfish_vm_"))
	RegisterMethods(triggerfish.VM{}, WithPrefix("triggerfish_vm_"), OnCluster(cluster.NameTriggerfish))
	AggregatePrefix("triggerfish", "Configure the LAN OpenBSD host")
	RegisterGroup([]any{
		openbsd.Unattended{}, frontends.Maintenance{}, frontends.Monitoring{},
		frontends.Web{}, frontends.MailDNS{},
	}, WithPrefix("frontends_"), OnCluster(cluster.NameFrontends))
	RegisterOnCluster(cluster.NameFrontends, frontends.WireGuard{})

	RegisterMethods(dtail.Deployment{}, WithPrefix("pis_netbsd_dtail_"), OnCluster(cluster.NameNetBSDPis))
	// Standalone rocky has no dserver; keep its broader unattended role separate.
	RegisterMethods(dtail.Deployment{}, WithPrefix("rocky_dtail_"), OnCluster(cluster.NameRockyDtail))
	// The in-house repository only carries dtail, so the same hosts use it.
	RegisterOnCluster(cluster.NameRockyDtail, rocky.PkgRepo{})
	RegisterMethods(dtail.Deployment{}, WithPrefix("freebsd_dtail_"), OnCluster(cluster.NameFreeBSD))

	RegisterMethods(netbsd.Unattended{}, WithPrefix("pis_netbsd_"), OnCluster(cluster.NameNetBSDPis))
	RegisterMethods(netbsd.PkgRepo{}, WithPrefix("pis_netbsd_pkg_repo_"), OnCluster(cluster.NameNetBSDPis))
	RegisterMethods(netbsd.Periodic{}, WithPrefix("pis_netbsd_periodic_"), OnCluster(cluster.NameNetBSDPis))
	RegisterOnCluster(cluster.NameNetBSDPis, netbsd.Goprecords{})
	RegisterMethods(netbsd.Network{}, WithPrefix("pis_netbsd_network_"), OnCluster(cluster.NameNetBSDPis))
	RegisterMethods(netbsd.HostFile{}, WithPrefix("pis_netbsd_hosts_"), OnCluster(cluster.NameNetBSDPis))
	RegisterMethods(netbsd.Resolver{}, WithPrefix("pis_netbsd_resolver_"), OnCluster(cluster.NameNetBSDPis))
	RegisterMethods(netbsd.Controller{}, WithPrefix("pis_netbsd_controller_"), OnCluster(cluster.NameNetBSDPis))
	RegisterMethods(netbsd.ShellyTLS{}, WithPrefix("pis_netbsd_shelly_tls_"), OnCluster(cluster.NameNetBSDPis))
	RegisterMethods(netbsd.OpenPaper{}, WithPrefix("pis_netbsd_openpaper_"), OnCluster(cluster.NameNetBSDPis))
	AggregatePrefix("pis_netbsd_openpaper", "Install the OpenPaper image CGI on pi0/pi1")

	RegisterMethods(rocky.Unattended{}, WithPrefix("rocky_"), OnCluster(cluster.NameRockyAll))
	RegisterMethods(rocky.HostFile{}, WithPrefix("rocky_hosts_"), OnCluster(cluster.NameRockyAll))
	RegisterMethods(rocky.Resolver{}, WithPrefix("rocky_resolver_"), OnCluster(cluster.NameRockyAll))
	// Only hosts WithData(rocky.BhyveGuest{}) get the unit (EachHostWith).
	RegisterMethods(rocky.PowerButton{}, WithPrefix("rocky_power_button_"), OnCluster(cluster.NameRockyAll))
	// Only the Pis boot the SIG AltArch kernel dnf updateinfo cannot audit.
	// Its rocky_kernel_audit_ prefix keeps it in the "rocky" aggregate;
	// rocky_kernel_audit_packages installs its own ksh interpreter, so it
	// also deploys on its own.
	RegisterOnCluster(cluster.NameRockyPis, rocky.KernelAudit{}, rocky.Goprecords{})
	// wg0 on the Pis: firewalld zone first, then wg-quick as on the r-nodes.
	RegisterOnCluster(cluster.NameRockyPis, rocky.Mesh{})
	// The status file the frontends read over wg0 (tr4).
	RegisterOnCluster(cluster.NameRockyPis, rocky.Status{})
	// Host-local settings from gonf secrets (pis/<host>/aux/...): the
	// Operational listen/address steps and the routine aux service tasks
	// (ts4), which join the rocky aggregate.
	RegisterOnCluster(cluster.NameRockyPis, rocky.Aux{})
	RegisterMethods(pihole.Deployment{}, WithPrefix("pihole_"), OnCluster(cluster.NameRockyPis))
	RegisterOnCluster(cluster.NameRockyPis, pihole.Firewall{})
	// The indoor camera's own settings, applied from the wg2 laptops.
	RegisterMethods(camera.Incam0{}, WithPrefix("camera_incam0_"))
	// motionEye on pi2 only (its tasks narrow with WhenX companions).
	RegisterMethods(motioneye.Deployment{}, WithPrefix("motioneye_"), OnCluster(cluster.NameRockyPis))

	RegisterMethods(rnodes.Maintenance{}, WithPrefix("rnodes_"), OnCluster(cluster.NameRockyK3s))
	RegisterOnCluster(cluster.NameRockyK3s, rnodes.Base{}, rnodes.K3s{}, rnodes.WireGuard{})
	RegisterOnCluster(cluster.NameRockyK3s, rnodes.NodePortGuard{})
	RegisterOnCluster(cluster.NameRockyK3s, rnodes.Firewall{})

	RegisterMethods(freebsd.Unattended{}, WithPrefix("freebsd_"), OnCluster(cluster.NameFreeBSD))
	// One Resolver recipe, two clusters: private_interfaces names each
	// cluster's LAN interfaces (the bridge vm-public, which carries the
	// f-host addresses after the task 764 move, and its member re0; vtnet0 on the guest).
	RegisterOnCluster(cluster.NameFreeBSD, freebsd.Resolver{Interface: freebsd.LabBridge + " re0", Owner: "freebsd_resolver_conf, tasks u54 and 764"})
	RegisterMethods(freebsd.GuestHosts{}, WithPrefix("freebsd_guest_hosts_"), OnCluster(cluster.NameFreeBSDGuest))
	// The normally stopped guest is pushed by name when it next runs (v54);
	// freebsd_guest_resolver_conf also joins the freebsd aggregate, where its
	// hostname guard skips the f-hosts.
	RegisterMethods(freebsd.Resolver{Interface: "vtnet0", Owner: "freebsd_guest_resolver_conf, task v54"}, WithPrefix("freebsd_guest_resolver_"), OnCluster(cluster.NameFreeBSDGuest))
	RegisterMethods(freebsd.ZfsKeys{}, WithPrefix("freebsd_zfskeys_"), OnCluster(cluster.NameFreeBSD))
	RegisterMethods(freebsd.ShellyFans{}, WithPrefix("freebsd_shellyfans_"), OnCluster(cluster.NameFreeBSD))
	RegisterMethods(freebsd.RootMail{}, WithPrefix("freebsd_rootmail_"), OnCluster(cluster.NameFreeBSD))
	// Carp, NFS and Relayd serve the CARP pair: their f0/f1-only tasks
	// narrow further with WhenHostnameIn companions.
	RegisterOnCluster(cluster.NameFreeBSD,
		freebsd.Carp{}, freebsd.NFS{}, freebsd.Relayd{}, freebsd.Firewall{},
		freebsd.Periodic{}, freebsd.Zrepl{}, freebsd.Zusb{}, freebsd.Apcupsd{},
		freebsd.Bhyve{}, freebsd.Debug{}, freebsd.Microcode{}, freebsd.Loader{},
		freebsd.Base{}, freebsd.Baseline{}, freebsd.Goprecords{},
		freebsd.Monitoring{}, freebsd.F3sctl{}, freebsd.WireGuard{},
		freebsd.Uplink{})

	RegisterMethods(garage.Deployment{}, WithPrefix("garage_"), OnCluster(cluster.NameGarage))
	// Controller-local and Operational: wireguard_mesh_install runs
	// ~/git/wireguardmeshgenerator on the laptop, which pushes to the whole
	// mesh itself. No OnCluster (it targets no gonf cluster) and no aggregate
	// matches ^wireguard_.
	RegisterMethods(wireguard.Mesh{})

	// A pattern Aggregate never picks up an Operational() task, so the
	// frontends aggregate leaves out the explicit, by-name actions:
	// frontends_acme_invoke (requesting certificates; setup only installs
	// the ACME config and daily hook), frontends_irc_bouncer (the existing
	// ZNC deployment) and frontends_ping (the push-pipeline diagnostic).
	// A new frontends_* task joins the aggregate unless it is Operational.
	AggregatePrefix("frontends", "Install all frontend configuration except explicit ACME invocation")
	AggregatePrefix("pis_netbsd")
	AggregatePrefix("rocky")
	AggregatePrefix("rocky_kernel_audit", "Install the Rocky Pi kernel CVE audit")
	AggregatePrefix("pihole", "Install the Pi-hole Docker deployment on pi2/pi3")
	AggregatePrefix("camera_incam0", "Keep the indoor camera incam0's own settings as declared (from earth/zen)")
	AggregatePrefix("motioneye", "Install motionEye (Docker), its picture pruner and its S3 uploader on pi2")
	AggregatePrefix("rnodes")
	AggregatePrefix("freebsd")
	AggregatePrefix("garage", "Install all Garage configuration")
}
