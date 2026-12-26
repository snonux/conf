package triggerfish

import (
	"git.buetow.org/conf/gonf/paths"
	. "git.buetow.org/gonf/api"
)

// VMImage remasters and copies the Rocky install ISO on the controller.
// Register it WITHOUT OnCluster and run the tasks by name on the laptop:
//
//	./gonf.sh triggerfish_vm_remaster
//	./gonf.sh triggerfish_vm_copy
//
// The ISO is ~1.5G. gonf File packaging would read it fully into memory on
// the 8G router, so the copy is scp instead of InstallFile.
type VMImage struct{}

const (
	rockyOfficialISO    = ".cache/rocky-vmd/Rocky-10.3-x86_64-minimal.iso"
	rockyUnattendedISO  = ".cache/rocky-vmd/Rocky-10.3-x86_64-unattended.iso"
	rockyISOStaging     = "/home/paul/rocky-10.3-unattended.iso"
	rockyISOGuest       = "/home/vm/rocky-10.3-unattended.iso"
	assistantsDisk      = "/home/vm/assistants.img"
	assistantsVM        = "assistants"
	// 5G is the smallest size that can hold the chart's server, agent
	// and browser limits together. The host keeps the rest of its 8G.
	assistantsMemory    = "5G"
	assistantsDiskSize  = "20G"
	triggerfishCopyHost = "paul@triggerfish.lan.buetow.org"
)

func (VMImage) OptsRemaster() TaskOptions {
	return TaskOptions{Unprivileged(), Operational()}
}

// Remaster writes the serial-console kickstart ISO used by the vmd guest.
func (VMImage) Remaster() {
	script := paths.GonfAsset("triggerfish", "remaster-rocky-vmd")
	WhenPathExists(script, func() {
		RequireControllerFile(Home(rockyOfficialISO),
			"Rocky 10.3 minimal ISO",
			"download Rocky-10.3-x86_64-minimal.iso into ~/.cache/rocky-vmd")
		Command("bash", List(script))
	})
}

func (VMImage) OptsCopy() TaskOptions {
	return TaskOptions{Unprivileged(), Operational()}
}

// Copy scps the remastered ISO to the router's staging path.
func (VMImage) Copy() {
	iso := Home(rockyUnattendedISO)
	RequireControllerFile(iso, "remastered Rocky ISO",
		"run triggerfish_vm_remaster first")
	Command("scp", List("-o", "BatchMode=yes", "-P", "22",
		iso, triggerfishCopyHost+":"+rockyISOStaging))
}

// VM manages the triggerfish vmd host and the Rocky guest used to check
// that a Linux VM can run on the router. The guest is only a later
// fallback for when the k3s cluster is down; k3s remains the main
// assistants host. Every task is Operational: a routine triggerfish
// deploy must not start an installer. PF is left alone; the guest is
// checked on the serial console.
type VM struct{ RequiresRoot }

func (VM) OptsHost() TaskOptions { return TaskOptions{Operational()} }

// Host enables vmd, writes vm.conf and installs the guest helper.
func (VM) Host() {
	EnsureDir("/home/vm", RootOwned)
	// vmd -n refuses a vm.conf whose disk is missing, so create it first.
	Command("vmctl", List("create", "-s", assistantsDiskSize, assistantsDisk),
		Creates(assistantsDisk))
	Require("staged Rocky ISO is on the router", "test", List("-f", rockyISOStaging))
	Command("/bin/cp", List(rockyISOStaging, rockyISOGuest),
		Unless("cmp", List("-s", rockyISOStaging, rockyISOGuest)))
	conf := File("/etc/vm.conf", WithContent(assistantsVMConf()), RootOwned,
		WithValidation("vmd", List("-n", "-f", CandidatePath)))
	Script("/usr/local/sbin/vm-assistants", paths.GonfAsset("triggerfish", "vm-assistants"))
	// Empty flags replace the default vmd_flags=NO so the daemon can run.
	Service("vmd", WithFlags(""), DependsOn(conf))
	Command("vmctl", List("reload"), OnChange(conf),
		OnlyIf("test", List("-S", "/var/run/vmd.sock")))
}

func (VM) OptsDisk() TaskOptions {
	return TaskOptions{Needs(VM.Host), Operational()}
}

// Disk installs the staged ISO under /home/vm. Host already created the disk.
func (VM) Disk() {
	Require("staged Rocky ISO is on the router", "test", List("-f", rockyISOStaging))
	Require("guest disk is in place", "test", List("-f", assistantsDisk))
	Command("/bin/cp", List(rockyISOStaging, rockyISOGuest),
		Unless("cmp", List("-s", rockyISOStaging, rockyISOGuest)))
}

func (VM) OptsInstall() TaskOptions {
	return TaskOptions{Needs(VM.Disk), Operational()}
}

// Install starts the unattended Rocky install and waits for the guest to power off.
//
// The wait can outlast gonf's default 5-minute command timeout:
// ./gonf.sh -cmd-timeout 45m -host-timeout 50m cluster triggerfish triggerfish_vm_install
func (VM) Install() {
	Require("guest ISO is in place", "test", List("-f", rockyISOGuest))
	Require("guest disk is in place", "test", List("-f", assistantsDisk))
	Command("/usr/local/sbin/vm-assistants", List("install"))
}

func (VM) OptsBoot() TaskOptions {
	return TaskOptions{Needs(VM.Install), Operational()}
}

// Boot starts the installed guest from disk and checks the serial console.
func (VM) Boot() {
	Command("/usr/local/sbin/vm-assistants", List("boot-check"))
}

// assistantsVMConf is the vmd config for the fallback guest. disable keeps a
// router reboot from starting it. The lab switch attaches tap0 to bridge0,
// which lab-final joins to igc1; the pinned MAC matches the DHCP reservation.
// The guest is a k3s-down fallback, not the main assistants host.
func assistantsVMConf() string {
	return `# gonf triggerfish VM. The guest stays disabled so a router
# reboot does not start it; start it with vmctl.
switch "lab" {
	interface ` + labBridge + `
}
vm "` + assistantsVM + `" {
	disable
	memory ` + assistantsMemory + `
	cpus 2
	disk "` + assistantsDisk + `"
	# vmd's virtio-SCSI CD-ROM can load Anaconda stage2 but then fail to
	# set up the package repo. Attach the same ISO as a second virtio disk
	# so the installer can read it as /dev/vdb.
	disk "` + rockyISOGuest + `"
	cdrom "` + rockyISOGuest + `"
	interface ` + assistantsTap + ` {
		switch "lab"
		locked lladdr ` + assistantsMAC + `
	}
}
`
}
