package triggerfish

import (
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"

	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/paths"
)

// localOnlyIPv6Policy keeps router autoconfiguration and temporary addressing
// off on the lab port of every local-only profile. It is two lines on
// purpose: netstart(8) turns a third word of an "inet6" line into a prefix
// length, so the former single line "inet6 -autoconf -temporary" ran
// "ifconfig igc0 inet6 -autoconf prefixlen -temporary" at boot (i44). Each
// line here reaches ifconfig verbatim. On the uplink igc0 the o34 NAT66
// stages replace both lines with uplinkIPv6Line (ipv6wifi.go), which netstart
// also passes verbatim; the lab port keeps them (lab-igc1, lab-final).
const localOnlyIPv6Policy = "inet6 -autoconf\ninet6 -temporary\n"

// Profiles stages router candidates without installing or activating them.
type Profiles struct{ RequiresRoot }

// RouterProfiles carries verified migration dependencies from inventory.
type RouterProfiles struct {
	// BootCanary adds a fixed, reserved alias only to the o34 NAT66 profile
	// and the g24 camera-igc3 profile (see bootCanaryStage; never c24's
	// lab-igc1 or j24's lab-final).
	BootCanary bool
	// RetainProvisioningAlias keeps the old 192.168.11.2 alias in every
	// candidate. This retains its address only: any active provisioning
	// clients need explicit reviewed PF permissions. j24 retired the alias:
	// the inventory leaves it false (after b24 no client shares igc0).
	RetainProvisioningAlias bool
	// TemporaryFlows are reviewed routed dependencies during mixed-address stages.
	TemporaryFlows []MigrationFlow
	// Aux is the aux forward (aux.go). Candidates fills it from the gonf
	// secret triggerfish/aux/forward, never the inventory, so its values stay
	// out of this repository; the zero value renders nothing.
	Aux AuxForward
}

// MigrationFlow permits one source, destination and transport port while staging.
// Use literal host addresses: subnet-wide exceptions are deliberately unsupported.
type MigrationFlow struct {
	Source, Destination, Protocol string
	Port                          uint16
}

type routerStage struct {
	name, lab, wifi, camera string
	recovery, temporary     bool
}

// OptsCandidates excludes profile preparation from routine aggregate deployment.
func (Profiles) OptsCandidates() TaskOptions { return TaskOptions{Operational()} }

// Candidates stages inactive network, firewall and service configuration bundles.
//
// The aux forward of lab-final comes from the gonf secret
// triggerfish/aux/forward (MustSecret): a controller without it fails the
// recording instead of staging a lab-final that drops the live forward.
func (Profiles) Candidates() {
	EachHost(func(data RouterProfiles) {
		candidates, err := renderWithAux(data)
		if err != nil {
			Refuse("File", "/etc/gonf/router-profiles", err)
			return
		}
		EnsureDir("/etc/gonf/router-profiles", RootPrivate)
		// In a fixed order, so that equal candidates make equal plans.
		for _, profile := range slices.Sorted(maps.Keys(candidates)) {
			dir := "/etc/gonf/router-profiles/" + profile
			EnsureDir(dir, RootPrivate)
			for _, name := range slices.Sorted(maps.Keys(candidates[profile])) {
				File(dir+"/"+name, WithContent(candidates[profile][name]), RootPrivate)
			}
		}
	})
}

// renderWithAux renders the profiles with the aux forward of the gonf secret
// triggerfish/aux/forward (MustSecret, see Candidates).
func renderWithAux(data RouterProfiles) (map[string]map[string]string, error) {
	aux, err := ParseAuxForward(MustSecret(paths.TriggerfishSecret("aux/forward")))
	if err != nil {
		return nil, err
	}
	data.Aux = aux
	return RenderProfiles(data)
}

// RenderProfiles returns inactive candidates for offline review and native validation.
// It performs no I/O and never reads keys or modifies router state.
func RenderProfiles(data RouterProfiles) (map[string]map[string]string, error) {
	if err := validateMigrationFlows(data.TemporaryFlows); err != nil {
		return nil, err
	}
	if err := validateOpenPaperReservations(); err != nil {
		return nil, err
	}
	profiles := make(map[string]map[string]string)
	// The o34 NAT66 stage (ipv6wifi.go) is the oldest profile kept: lab and
	// cameras on igc0 with the ISP LAN, Wi-Fi on igc2.
	for _, stage := range ipv6Stages() {
		profiles[stage.name] = ipv6Files(stage, data)
	}
	// g24 camera port (camera.go) builds on the o34 NAT66 profile.
	for _, stage := range cameraStages() {
		profiles[stage.name] = cameraFiles(stage, data)
	}
	// c24 lab port (lab.go) builds on the g24 camera profile.
	for _, stage := range labStages() {
		profiles[stage.name] = labFiles(stage, data)
	}
	return profiles, nil
}

// profileFiles renders the IPv4 and ULA files every profile shares. The
// callers (ipv6Files and the stages built on it) add the IPv6, NAT66 and
// stage-specific notes, ACTIVATION.txt included. g74 pruned the historical
// shared-wire stages (shared-igc0 ... final, wifi-ipv6-uplink) that used
// this function alone (IQ topics/infra/f3s/network/router/cleanup.md
// item 10a).
func profileFiles(s routerStage, data RouterProfiles) map[string]string {
	files := map[string]string{
		"hostname.igc0": "inet 192.168.1.2 255.255.255.0\n",
		"hostname.igc1": "up\n", "hostname.igc2": "up\n", "hostname.igc3": "up\n",
		"mygate":                   "192.168.1.1\n",
		"sysctl.conf.fragment":     "net.inet.ip.forwarding=1\nnet.inet6.ip6.forwarding=0\n",
		"ntpd.conf":                "listen on 10.20.0.1\nlisten on 10.30.0.1\nservers pool.ntp.org\n",
		"dhcpd.conf":               profileDHCP(s),
		"jetkvm-reservations.conf": jetKVMReservations(),
		"unbound.conf":             profileDNS(),
		"services.conf":            profileServices(s),
		// Deliberately unusable until the separate VPN task supplies real keys/peers.
		"hostname.wg2.template": "# INACTIVE: VPN task must supply private key and authenticated /32 peers.\n# inet 10.99.0.1 255.255.255.0\n# wgport 51822\n# Laptop AllowedIPs 10.99.0.2/32; phone 10.99.0.3/32.\n",
	}
	if data.RetainProvisioningAlias {
		files["hostname.igc0"] += "inet alias 192.168.11.2 255.255.255.0\n"
	}
	for _, zone := range []struct{ iface, address string }{
		{s.lab, "10.20.0.1"}, {s.wifi, "10.30.0.1"}, {s.camera, "10.40.0.1"},
	} {
		files["hostname."+zone.iface] += "inet alias " + zone.address + " 255.255.255.0\n"
	}
	files["hostname."+s.lab] += "inet6 alias fd02:ca0b:f1cb:20::1 64\n"
	files["hostname."+s.lab] += localOnlyIPv6Policy
	if data.BootCanary && bootCanaryStage(s.name) {
		files["hostname.igc0"] += "inet alias 10.20.0.254 255.255.255.0\n"
		files["ntpd.conf"] += "# gonf boot canary: 10.20.0.254\n"
	}
	if s.recovery {
		files["hostname.igc1"] += "inet alias 10.98.0.1 255.255.255.0\n"
	}
	// lab-final's aux host aliases follow each port's /24 line (aux.go).
	appendAuxHostnames(files, s, data)
	return files
}

// bootCanaryStage names the profiles whose unconfirmed trial may carry the
// fixed reboot canary: the NAT66 profiles (o34, g24), whose persistence
// across a real reboot is part of their acceptance (u14 proved it first on
// the since pruned shared profile). Both keep the lab zone on igc0, where the
// canary alias lives. c24's lab-igc1 and j24's lab-final are NAT66 profiles
// too but are excluded: their lab prefix is on igc1, so the igc0 canary
// would put 10.20.0.0/24 on two ports (router-rollback refuses that, and its
// canary_profile excludes them as well).
func bootCanaryStage(name string) bool {
	return nat66Stage(name) && !labPortStage(name)
}

func validateMigrationFlows(flows []MigrationFlow) error {
	for _, flow := range flows {
		for _, address := range []string{flow.Source, flow.Destination} {
			ip, err := netip.ParseAddr(address)
			if err != nil || !ip.Is4() || !ip.IsPrivate() {
				return fmt.Errorf("migration flow requires private literal IPv4 hosts: %q", address)
			}
		}
		if !slices.Contains([]string{"tcp", "udp"}, flow.Protocol) || flow.Port == 0 {
			return fmt.Errorf("invalid migration transport %q port %d", flow.Protocol, flow.Port)
		}
	}
	return nil
}

// labIPv6Rules permits only lab ULA neighbour discovery and echo to the router.
// Every o34 IPv6 stage starts its IPv6 block with it: the lab ULA stays
// local-only (no transit) in every profile.
func labIPv6Rules() string {
	return `# Native IPv6 is local-only; allow address resolution on the lab link.
pass quick on $lab_if inet6 proto icmp6 icmp6-type { neighbrsol, neighbradv }
pass in quick on $lab_if inet6 proto icmp6 from fd02:ca0b:f1cb:20::/64 to fd02:ca0b:f1cb:20::1 icmp6-type echoreq keep state
`
}

// profilePFWithIPv6 renders the shared IPv4 policy around one IPv6 rule block.
// The IPv6 block must end in a quick inet6 default deny: every IPv6 rule after
// it is unreachable, so all IPv6 permits live inside the block. The header
// names the profile without claiming it is inactive: the same bytes are the
// staged candidate and, once a trial is confirmed, the live /etc/pf.conf.
// The parts keep the file order every accepted profile was reviewed in:
// header with translation and default block, IPv6, anti-spoofing, the
// lab-final aux forward and camera deny, the shared permits, the per-stage
// permits. On lab-final the last of those is the OpenPaper frame permit
// (openPaperFrameRules). Older profiles do not render it, so their bytes
// stay as reviewed.
func profilePFWithIPv6(s routerStage, data RouterProfiles, ipv6 string) string {
	rules := pfHeader(s) + ipv6 + pfAntiSpoofing(s)
	// The aux forward (lab-final only) precedes the camera deny (aux.go).
	rules += auxRules(s, data)
	if cameraZoneStage(s.name) {
		rules += cameraZoneRules(s)
	}
	return rules + oldManagementRules(s) + pfSharedPermits() +
		shellyControllerRules() + pfStagePermits(s, data)
}

// pfHeader renders the macros, tables, IPv4 translation and the default
// block. The IPv4 match rules stay ahead of every quick rule (a quick rule
// ends evaluation, so a later match would never translate).
func pfHeader(s routerStage) string {
	return fmt.Sprintf(`# gonf router profile %s, applied only by router-rollback. No blanket pass; wg0/wg1 are not configured here.
lab_if = "%s"
wifi_if = "%s"
cam_if = "%s"
set skip on lo
set state-policy floating
# Non-public destinations cannot use the public-internet exception.
table <nonpublic> const { 0.0.0.0/8, 10.0.0.0/8, 100.64.0.0/10, 127.0.0.0/8, 169.254.0.0/16, 172.16.0.0/12, 192.0.0.0/24, 192.0.2.0/24, 192.168.0.0/16, 198.18.0.0/15, 198.51.100.0/24, 203.0.113.0/24, 224.0.0.0/4, 240.0.0.0/4 }
table <lab> const { 10.20.0.0/24 }
table <wifi> const { 10.30.0.0/24 }
table <outdoor> const { 10.40.0.11, 10.40.0.12, 10.40.0.13, 10.40.0.14 }
# JetKVM DHCP reservations (jetKVMReservations); wg2 WebRTC UDP is scoped to these.
table <jetkvm> const { 10.20.0.151, 10.20.0.158, 10.20.0.191, 10.20.0.198 }
# Intentionally empty; recorder source/ports require separate acceptance.
table <recorders> persist
# Empty and no permit/NAT rule: firmware updates remain closed.
table <camera_updates> persist
match out on igc0 inet from { 10.20.0.0/24, 10.30.0.0/24 } to ! <nonpublic> nat-to 192.168.1.2
block return log all
`, s.name, s.lab, s.wifi, s.camera)
}

// pfAntiSpoofing lets each zone arrive only on its current physical
// interface. In shared stages this is source filtering, not isolation from
// same-wire attackers.
func pfAntiSpoofing(s routerStage) string {
	rules := ""
	for _, zone := range []struct{ iface, prefix string }{
		{s.lab, "10.20.0.0/24"}, {s.wifi, "10.30.0.0/24"}, {s.camera, "10.40.0.0/24"},
		{"igc1", "10.98.0.0/24"}, {"wg2", "10.99.0.0/24"},
	} {
		if zone.prefix == "10.98.0.0/24" && !s.recovery {
			continue // j24: the recovery subnet is gone, nothing to anti-spoof
		}
		rules += fmt.Sprintf("block drop in quick on ! %s inet from %s to any\n", zone.iface, zone.prefix)
	}
	return rules
}

// pfSharedPermits is the permit block every profile shares: the wg2
// endpoint, router-originated traffic, the tagged transit egress, the zones'
// internet, router services and the wg2 laptop's lab permits.
func pfSharedPermits() string {
	return `pass in on { igc0 $wifi_if } inet proto udp to { 192.168.1.2, 10.30.0.1 } port 51822 keep state
# Router-originated public IPv4 services, including DNS and clock sync.
pass out on igc0 inet from 192.168.1.2 to ! <nonpublic> keep state
# A forwarded packet is filtered again on egress. Only ingress-authorized
# transit carries this internal tag; an inbound state alone is insufficient.
pass out inet tagged gonf_transit keep state
pass in on $lab_if inet from <lab> to ! <nonpublic> tag gonf_transit keep state
pass in on $wifi_if inet from <wifi> to ! <nonpublic> tag gonf_transit keep state
# Local DNS, clock sync and management. No private upstream resolver dependency.
pass in on $lab_if inet proto { tcp udp } from <lab> to 10.20.0.1 port 53 keep state
pass in on $wifi_if inet proto { tcp udp } from <wifi> to 10.30.0.1 port 53 keep state
pass in on $lab_if inet proto udp from <lab> to 10.20.0.1 port 123 keep state
pass in on $wifi_if inet proto udp from <wifi> to 10.30.0.1 port 123 keep state
pass in on $lab_if inet proto tcp from <lab> to 10.20.0.1 port 22 keep state
pass in on $lab_if inet proto icmp from <lab> to 10.20.0.1 keep state
# Distinct authenticated peers; no NAT between wg2 and the lab. The laptops
# earth (10.99.0.2) and zen (10.99.0.4, since 2026-12-06) get the same
# permits; the phone (10.99.0.3) only DNS and lab HTTPS.
# Pi-hole DNS contract: every peer, both DNS transports, only the resolver pair.
pass in on wg2 inet proto { tcp udp } from { 10.99.0.2, 10.99.0.3, 10.99.0.4 } to { 10.20.0.127, 10.20.0.128 } port 53 tag gonf_transit keep state
pass in on wg2 inet proto tcp from { 10.99.0.2, 10.99.0.4 } to <lab> port { 22, 80, 443 } tag gonf_transit keep state
pass in on wg2 inet proto tcp from { 10.99.0.2, 10.99.0.4 } to 10.20.0.138 port 2323 tag gonf_transit keep state
# n44: laptop to the Syncthing NodePort on the k3s nodes (direct sync, no relay).
pass in on wg2 inet proto tcp from { 10.99.0.2, 10.99.0.4 } to { 10.20.0.120, 10.20.0.121, 10.20.0.122 } port 32200 tag gonf_transit keep state
# DTail: laptop to dserver (TCP 2222) on the lab hosts; the host guards admit the same identity.
pass in on wg2 inet proto tcp from { 10.99.0.2, 10.99.0.4 } to <lab> port 2222 tag gonf_transit keep state
# JetKVM web console: TCP 80 loads the UI, but WebRTC media uses Pion's
# ephemeral UDP range (1024–65535) on the four reserved JetKVM addresses.
# Without this, earth/zen over wg2 get login=200 and a stuck ICE session.
pass in on wg2 inet proto udp from { 10.99.0.2, 10.99.0.4 } to <jetkvm> port 1024:65535 tag gonf_transit keep state
pass in on wg2 inet proto tcp from 10.99.0.3 to <lab> port 443 tag gonf_transit keep state
pass in on wg2 inet proto tcp from { 10.99.0.2, 10.99.0.4 } to 10.99.0.1 port 22 keep state
pass in on wg2 inet proto icmp from { 10.99.0.2, 10.99.0.4 } to { 10.99.0.1, 10.20.0.0/24 } tag gonf_transit keep state
`
}

// pfStagePermits renders the permits that depend on the stage: the old
// recovery subnet and lab-igc1's recovery receipt (pfRecoveryPermits), DHCP
// on the served ports (pfDHCPPermits), reviewed migration flows
// (pfTemporaryFlows) and, on lab-final only, the OpenPaper frame permit
// (openPaperFrameRules). Split so each part stays below the CRAP limit at
// zero coverage (./gonf has no unit tests; the router fixture suite checks
// the rendered result).
func pfStagePermits(s routerStage, data RouterProfiles) string {
	return pfRecoveryPermits(s) + pfDHCPPermits(s) + pfTemporaryFlows(s, data) +
		openPaperFrameRules(s)
}

// pfRecoveryPermits lets the wg2 laptops reach the old recovery subnet while a
// stage keeps it, and adds lab-igc1's recovery receipt rules.
func pfRecoveryPermits(s routerStage) string {
	rules := ""
	if s.recovery {
		rules += "pass in on wg2 inet proto tcp from { 10.99.0.2, 10.99.0.4 } to 10.98.0.0/24 port { 22, 443 } tag gonf_transit keep state\n"
		rules += "pass in on wg2 inet proto icmp from { 10.99.0.2, 10.99.0.4 } to 10.98.0.0/24 tag gonf_transit keep state\n"
	}
	if s.name == labProfileName {
		rules += labRecoveryProofRules()
	}
	return rules
}

// pfDHCPPermits admits DHCP on the lab port once it is igc1 and on Wi-Fi on
// igc2 (the ports dhcpInterfaces lists).
//
// Before dhcpd offers a dynamic address it pings it, and leaves it alone when
// something answers. The Wi-Fi zone has the dynamic range, so the router may
// send that echo request there; without the permit every ping failed with
// "Permission denied" and an address in use could be handed out (task 0f5).
func pfDHCPPermits(s routerStage) string {
	rules := ""
	if s.lab == "igc1" {
		rules += "pass in on igc1 inet proto udp from any port 68 to { 255.255.255.255, 10.20.0.1 } port 67 keep state\npass out on igc1 inet proto udp from 10.20.0.1 port 67 to any port 68 keep state\n"
	}
	if s.wifi == "igc2" {
		rules += "pass in on igc2 inet proto udp from any port 68 to { 255.255.255.255, 10.30.0.1 } port 67 keep state\npass out on igc2 inet proto udp from 10.30.0.1 port 67 to any port 68 keep state\n"
		rules += "pass out on igc2 inet proto icmp from 10.30.0.1 to <wifi> icmp-type echoreq keep state\n"
	}
	return rules
}

// pfTemporaryFlows renders the reviewed migration flows of a temporary stage:
// explicit source and target only, no generic private-network pass.
func pfTemporaryFlows(s routerStage, data RouterProfiles) string {
	if !s.temporary {
		return ""
	}
	rules := ""
	for _, flow := range data.TemporaryFlows {
		rules += fmt.Sprintf("pass in on { igc0 $lab_if } inet proto %s from %s to %s port %d tag gonf_transit keep state\n", flow.Protocol, flow.Source, flow.Destination, flow.Port)
	}
	return rules
}

// shellyControllerRules permits only the existing Shelly controllers: pi0/pi1
// to both plugs, f0-f3 to the rack-fan plug, and the laptops (earth, zen) over
// wg2 to both.
// Replies use state. Wi-Fi does not initiate towards the lab from this
// block. The two lab-final exceptions live in other functions so the lines
// below stay byte-identical in every profile: the aux forward (aux.go) and
// the OpenPaper frame permit (openPaperFrameRules).
//
// p34: the plugs serve native HTTPS with private-CA certificates and every
// controller (f3sctl on pi0/pi1 and the laptop, the f0-f3 boot-fan helper)
// verifies them, so only TCP443 is admitted, in every stage. TCP80 (plain
// HTTP with digest auth) was removed once all callers were accepted on HTTPS;
// the plugs still listen on 80, which the router no longer forwards.
func shellyControllerRules() string {
	return `# Shelly controllers only (native HTTPS); replies use state, no Wi-Fi initiation to lab.
pass in on $lab_if inet proto tcp from { 10.20.0.130, 10.20.0.131, 10.20.0.132, 10.20.0.133 } to 10.30.0.28 port 443 tag gonf_transit keep state
pass in on $lab_if inet proto tcp from { 10.20.0.125, 10.20.0.126 } to { 10.30.0.28, 10.30.0.29 } port 443 tag gonf_transit keep state
pass in on wg2 inet proto tcp from { 10.99.0.2, 10.99.0.4 } to { 10.30.0.28, 10.30.0.29 } port 443 tag gonf_transit keep state
`
}

// dhcpInterfaces lists the ports dhcpd serves in a stage: the lab port once
// the lab has its own port (igc1), Wi-Fi on igc2, and in lab-final the
// camera port igc3 for the indoor camera's reservation (indoorCameraDHCP).
// The shared igc0 never appears. services.conf, the dhcpd.conf header and
// ACTIVATION.txt all derive from it.
func dhcpInterfaces(s routerStage) []string {
	interfaces := []string{}
	if s.lab == "igc1" {
		interfaces = append(interfaces, "igc1")
	}
	if s.wifi == "igc2" {
		interfaces = append(interfaces, "igc2")
	}
	if s.name == labFinalProfileName && s.camera == cameraPort {
		interfaces = append(interfaces, cameraPort)
	}
	return interfaces
}

// dhcpState describes dhcpd for a stage in rendered comments.
func dhcpState(s routerStage) string {
	if interfaces := dhcpInterfaces(s); len(interfaces) > 0 {
		return "dhcpd serves only " + strings.Join(interfaces, " ")
	}
	return "dhcpd stays disabled"
}

func profileDHCP(s routerStage) string {
	config := fmt.Sprintf("# gonf router profile %s: %s. Shared igc0 must NEVER run this server.\ndefault-lease-time 3600;\nmax-lease-time 7200;\n",
		s.name, dhcpState(s))
	if s.lab == "igc1" {
		config += labDHCPNetwork(s)
		config += jetKVMReservations()
	}
	if s.wifi == "igc2" {
		config += "subnet 10.30.0.0 netmask 255.255.255.0 {\n authoritative;\n range 10.30.0.100 10.30.0.239;\n option routers 10.30.0.1;\n option domain-name-servers 10.30.0.1;\n}\n"
	}
	// lab-final only: the OpenPaper reservations (empty until both frame
	// MACs are known) and the camera zone with the indoor camera's
	// reservation. The older profiles' dhcpd.conf stay byte-identical.
	if s.name == labFinalProfileName {
		config += openPaperReservations()
		config += indoorCameraDHCP()
	}
	return config
}

const labDHCPSubnet = "subnet 10.20.0.0 netmask 255.255.255.0 {\n option routers 10.20.0.1;\n option domain-name-servers 10.20.0.1;\n deny unknown-clients;\n}\n"

// labDHCPNetwork declares the lab DHCP network on igc1. OpenBSD dhcpd
// (dispatch.c discover_interfaces) matches a subnet against an interface's
// FIRST IPv4 address only and silently drops the interface when none
// matches. With the retained recovery address, igc1's address order depends
// on its history: a live activation adds 10.20.0.1 after 10.98.0.1, a boot
// follows hostname.igc1. c24 went live with dhcpd not serving igc1 for that
// reason (review B1). Both igc1 prefixes therefore share one network, the
// recovery subnet without a pool, and the server identifier is the lab
// gateway, the only igc1 address PF admits DHCP requests to.
//
// No "authoritative;" here on purpose (h24): OpenBSD dhcpd is authoritative
// by default (confpars.c root_group.authoritative = 1) and already NAKs an
// INIT-REBOOT or SELECTING request for a foreign address on igc1. A client
// still holding an ISP lease sends REBINDING requests (ciaddr set, no
// requested-address option), which dhcp.c dhcprequest() ignores whatever the
// setting, because it cannot tell them from RENEWING ones. Such a client moves
// to its reservation when the old lease expires or when it reboots.
func labDHCPNetwork(s routerStage) string {
	if !s.recovery {
		return labDHCPSubnet
	}
	return "# dhcpd binds igc1 by its first IPv4 address, either prefix; one network serves both.\n" +
		"shared-network igc1-lab {\n server-identifier 10.20.0.1;\n" +
		indent(labDHCPSubnet) +
		" subnet 10.98.0.0 netmask 255.255.255.0 {\n  deny unknown-clients;\n }\n}\n"
}

// indent prefixes every line of a block with one space.
func indent(block string) string {
	return " " + strings.ReplaceAll(strings.TrimSuffix(block, "\n"), "\n", "\n ") + "\n"
}

func jetKVMReservations() string {
	return `# Verified device IDs; do not infer f-host attachments.
host jetkvm-46793b0d4c8d45d { hardware ethernet 30:52:53:03:57:38; fixed-address 10.20.0.151; }
host jetkvm-e10a0883debf7d4a { hardware ethernet 30:52:53:08:97:97; fixed-address 10.20.0.158; }
host jetkvm-f72978d7f87aa969 { hardware ethernet 30:52:53:06:8b:21; fixed-address 10.20.0.191; }
host jetkvm-cee6ab4df2f88754 { hardware ethernet 30:52:53:04:a4:4b; fixed-address 10.20.0.198; }
`
}

// profileDNS is unbound.conf, identical in every profile. Its last line
// includes the fragments of unboundLocalDir (Base.LocalNames, localnames.go);
// an included fragment starts its own server clause, since the line follows
// the forward-zone clause. do-ip6: no stops unbound from reaching a
// forwarder over IPv6. AAAA queries that arrive on the IPv4 listeners
// are still answered.
//
// Queries go to the forwarders in plain text. DNS over TLS and an own trust
// anchor work on this unbound (tried on a spare port, 2026-12-23), but need
// two things first: router-rollback's validation refuses an
// auto-trust-anchor-file that does not exist yet, and with a wrong clock at
// boot no certificate is valid, so ntpd could not look up its servers.
func profileDNS() string {
	return `# gonf router profile, applied only by router-rollback. The chroot is OpenBSD's default.
# No trust anchor: both forwarders validate DNSSEC, unbound here does not.
server:
 interface: 127.0.0.1
 interface: 10.20.0.1
 interface: 10.30.0.1
 access-control: 127.0.0.0/8 allow
 access-control: 10.20.0.0/24 allow
 access-control: 10.30.0.0/24 allow
 access-control: 0.0.0.0/0 refuse
 do-ip6: no
 hide-identity: yes
 hide-version: yes
forward-zone:
 name: "."
 forward-addr: 9.9.9.9
 forward-addr: 1.1.1.1
include: "` + unboundLocalGlob + `"
`
}

func profileServices(s routerStage) string {
	interfaces := dhcpInterfaces(s)
	dhcp := "disabled"
	if len(interfaces) > 0 {
		dhcp = strings.Join(interfaces, " ")
	}
	return "# Declarative activation input; never source as rc.conf.local.\ndhcpd_interfaces=" + dhcp + "\nunbound=enabled\nntpd=enabled\nrad=disabled\nwg2=blocked-until-vpn-task\n"
}
