package triggerfish

import (
	"fmt"
	"strings"
)

// g24: the outdoor camera zone gets its own router port before any camera
// exists. Plan and acceptance live in IQ
// topics/infra/f3s/network/router/history
// (plan.md §8 and §13, migration.md Stage C). The profile is the live
// wifi-ipv6-nat66 profile (Wi-Fi NAT66 and the p34 Shelly TCP443 permits
// included) with 10.40.0.1/24 and its connected route moved from the shared
// igc0 to igc3, which stays uncabled until the human camera gate (m24).
// Measured recorder access and temporary update permits are later tasks
// (l24/n24); this profile opens neither.
const (
	cameraProfileName = "camera-igc3"
	// cameraPort is the dedicated, still uncabled outdoor camera port.
	cameraPort = "igc3"
)

// cameraStages lists the g24 stage: the wifi-ipv6-nat66 wiring (lab and the
// ISP LAN still share igc0, Wi-Fi on igc2, recovery on igc1) with the camera
// zone on its own port.
func cameraStages() []routerStage {
	return []routerStage{
		{cameraProfileName, "igc0", "igc2", cameraPort, true, true},
	}
}

// cameraFiles renders the g24 stage on top of the NAT66 files. The address
// move comes from the stage wiring (profileFiles), the explicit zone deny from
// profilePFWithIPv6 (cameraZoneStage); only the activation notes differ here.
// c24's labFiles (lab.go) starts from these files as well.
func cameraFiles(s routerStage, data RouterProfiles) map[string]string {
	files := ipv6Files(s, data)
	files["ACTIVATION.txt"] = cameraActivation(s)
	return files
}

// cameraZoneStage names the profiles that render the explicit camera-zone
// deny: camera-igc3 and the lab-port profiles built on it (c24's lab-igc1,
// j24's lab-final). router-rollback's camera_zone_profile lists the same
// names.
func cameraZoneStage(name string) bool {
	return name == cameraProfileName || labPortStage(name)
}

// indoorCamera is the Reolink FE-P fisheye on igc3 (2026-12-15), wired
// over a PoE injector. It keeps DHCP on (the factory default) and dhcpd
// hands it this address by its MAC (indoorCameraDHCP), so the address
// lives in gonf, not in the camera's settings. It is not an <outdoor>
// camera, so it sits outside .11-.14, and away from the aux host alias .87.
// The MAC was read from its DHCP discovers on igc3 (tcpdump, 2026-12-15).
const (
	indoorCamera    = "10.40.0.15"
	indoorCameraMAC = "ec:71:db:37:aa:75"
	// cameraRecorder is pi2, whose motionEye container (gonf motioneye
	// package, host network) reads the camera's RTSP sub-stream. It is a
	// literal, not the <recorders> table: router-rollback treats a mutable
	// table as naming the whole zone.
	cameraRecorder = "10.20.0.127"
)

// indoorCameraRules are lab-final's only permits into the camera zone, the
// shapes router-rollback's cam() admits (validate_camera): DHCP with the
// router's dhcpd (from any port 68, as a client has no address yet; dhcpd
// only answers the reserved MAC), the camera to the router's ntpd on
// 10.40.0.1 (ntpd.conf listens there in lab-final, labFiles), and the wg2
// laptops (earth, zen) to its web UI on TCP 80 and 443 and to Reolink's
// own Baichuan port 9000. Current Reolink firmware ships with every open
// port but 9000 closed (seen 2026-12-15 as a RST from the camera on 443);
// the first setup (admin password, enabling HTTP/HTTPS) goes over 9000,
// e.g. with reolink_aio from the laptop. The plain legs are only the igc3
// cable; wg2 carries them encrypted to the router. Every $cam_if rule is
// quick and comes before the zone's quick deny; the outbound web one also
// needs the transit tag, which only the wg2 ingress permit below sets for
// these sources (anti-spoofing admits 10.99.0.0/24 only on wg2). No
// internet, DNS, NAT or camera-initiated flow to any other host. The
// recorder pi2 (cameraRecorder) reads RTSP over TCP 554: inbound on the lab
// port with the transit tag, outbound on the camera port carrying it.
// ifBoundStates appends (if-bound); do not write it here.
func indoorCameraRules() string {
	return fmt.Sprintf(`# Indoor camera %[1]s (DHCP reservation): DHCP and NTP with the router,
# its web UI from the wg2 laptops (earth, zen), logged; the quick rules
# precede the deny below.
pass in log quick on $cam_if inet proto udp from any port 68 to { 255.255.255.255, 10.40.0.1 } port 67 keep state
pass out log quick on $cam_if inet proto udp from 10.40.0.1 port 67 to any port 68 keep state
pass in log quick on $cam_if inet proto udp from %[1]s to 10.40.0.1 port 123 keep state
pass out log quick on $cam_if inet proto tcp from { 10.99.0.2, 10.99.0.4 } to %[1]s port { 80, 443, 9000 } tagged gonf_transit keep state
pass in log on wg2 inet proto tcp from { 10.99.0.2, 10.99.0.4 } to %[1]s port { 80, 443, 9000 } tag gonf_transit keep state
# The recorder (motionEye on pi2) reads the camera's RTSP stream over TCP.
pass out log quick on $cam_if inet proto tcp from %[2]s to %[1]s port 554 tagged gonf_transit keep state
pass in log on $lab_if inet proto tcp from %[2]s to %[1]s port 554 tag gonf_transit keep state
`, indoorCamera, cameraRecorder)
}

// indoorCameraDHCP declares the camera zone for dhcpd on igc3 in lab-final:
// no pool, unknown clients get nothing, and the one reservation. The
// gateway and NTP server are the router; there is no DNS server, since the
// zone has no DNS permit. router-rollback (validate_camera_dhcp) refuses a
// pool or a missing "deny unknown-clients" in this subnet.
func indoorCameraDHCP() string {
	return fmt.Sprintf(`# Indoor camera on igc3: reservations only, no pool.
subnet 10.40.0.0 netmask 255.255.255.0 {
 option routers 10.40.0.1;
 option ntp-servers 10.40.0.1;
 deny unknown-clients;
}
host incam0 { hardware ethernet %s; fixed-address %s; }
`, indoorCameraMAC, indoorCamera)
}

// cameraZoneRules denies the camera port in both directions, logged. The
// catch-all "block return log all" already denies it; the quick rules keep
// the zone closed against non-quick permits without an interface, such as
// "pass out inet tagged gonf_transit", and give pflog a distinct rule. A
// later measured permit therefore has to be a quick rule placed before these
// lines (or replace them), with an if-bound state like every lab-final rule
// (l24, ifBoundStates). <outdoor> is the static allocation (no DHCP);
// <recorders> and <camera_updates> stay empty and unreferenced, so no NAT,
// internet, lab or Wi-Fi path reaches the zone. lab-final alone inserts the
// indoor camera's permits (indoorCameraRules) between the header comment and
// the deny: after the header, so the fixtures that cut or insert lines at
// "# g24 camera zone on" keep them, and before the quick deny, which would
// otherwise end evaluation. camera-igc3 and lab-igc1 keep their bytes.
func cameraZoneRules(s routerStage) string {
	rules := `# g24 camera zone on $cam_if: default deny both ways, logged.
# Static allocation <outdoor>, no DHCP, NAT, internet, router service or IPv6.
# Recorder and update permits belong to the later measured camera gate.
`
	if s.name != labFinalProfileName {
		rules = strings.Replace(rules, "$cam_if:", "$cam_if (uncabled):", 1)
	} else {
		rules = strings.Replace(rules, "no DHCP, NAT, internet, router service or IPv6.",
			"no NAT, internet or IPv6; DHCP and\n# NTP with the router only for the indoor camera's reservation below.", 1)
		rules += indoorCameraRules()
	}
	return rules + `block drop in log quick on $cam_if
block drop out log quick on $cam_if
`
}

func cameraActivation(s routerStage) string {
	return fmt.Sprintf(`G24 CANDIDATE: %s (wifi-ipv6-nat66 plus the camera zone on its own port)
Wiring: lab %s (still shared with the ISP LAN), Wi-Fi %s, recovery igc1,
cameras %s, UNCABLED until the separate human camera gate.
Moves 10.40.0.1/24 and its connected route from igc0 to %s, never on both.
Camera zone: static allocation <outdoor> 10.40.0.11-14 without DHCP, explicit
logged default deny in both directions, no NAT, internet, router service or
IPv6 (activation removes any IPv6 from %s). <recorders> and <camera_updates>
stay empty; measured recorder access and temporary update permits are later
tasks. Everything else is the wifi-ipv6-nat66 profile (Wi-Fi NAT66, Shelly
TCP443). Activate only through router-rollback as a timed trial.
Untested until cameras exist: real camera traffic and its pflog drops.
`, s.name, s.lab, s.wifi, s.camera, s.camera, s.camera)
}

// ifBoundStage names the profiles whose PF states are bound to the interface
// they were created on (l24): j24's lab-final, the profile that stays live
// when the cameras are cabled. The older profiles keep their accepted bytes.
// router-rollback's ifbound_profile lists the same names.
func ifBoundStage(name string) bool { return name == labFinalProfileName }

// ifBoundStates gives every pass rule of a rendered pf.conf an if-bound
// state (g24 review N2). With "set state-policy floating" PF looks a packet
// up in the state table before evaluating any rule, so a device on the
// camera port could inject packets matching a state created on another port,
// such as the replies to the router's own DNS and NTP queries on igc0 or a
// lab flow, and the quick camera deny would never see them. An if-bound
// state only matches packets on its own interface; every routed flow already
// has a pass rule on each side (the gonf_transit tag), so nothing that works
// today needs a floating state. The global policy stays floating on purpose:
// router-rollback's arm snapshot restores "set state-policy floating" plus
// the loaded rules (pfctl -sr), and the per-rule option travels with them.
// "keep state" gains the option; a pass without a state keyword gets an
// explicit "keep state (if-bound)" (PF's default is keep state). Rules with
// state options or "no state" would need their own handling: none exist, and
// router-rollback's if_bound_states refuses any stateful pass without it.
func ifBoundStates(pf string) string {
	lines := strings.Split(pf, "\n")
	for i, line := range lines {
		switch {
		case !strings.HasPrefix(line, "pass "):
		case strings.HasSuffix(line, " keep state"):
			lines[i] = line + " (if-bound)"
		case !strings.Contains(line, " state"):
			lines[i] = line + " keep state (if-bound)"
		}
	}
	pf = strings.Join(lines, "\n")
	return strings.Replace(pf, "set state-policy floating\n", "set state-policy floating\n"+
		"# l24: every pass rule keeps if-bound states, so a packet arriving on another\n"+
		"# port (a device on the camera port) never matches them; see ifBoundStates.\n", 1)
}
