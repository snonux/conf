package triggerfish

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// AuxForward is the router side of the aux host: one lab address that the
// other segments reach on a fixed set of ports. Its values (addresses and
// ports) are the gonf secret paths.TriggerfishSecret("aux/forward"), read by
// Profiles.Candidates, and never appear in this public repository. The zero
// value renders nothing.
//
// Two kinds of access are rendered, both only into lab-final (auxStage):
//
//   - routed: Wi-Fi clients and the wg2 laptop reach Target itself;
//   - local: a host address of the router on another segment (Local, keyed
//     by zone) forwards the ports to Target with rdr-to, for sources of that
//     segment only. Nothing else answers on such an address: every other
//     port hits the ruleset's default block.
//
// All rules are quick, logged (pflog) and tagged gonf_transit, so the
// existing tagged egress permit forwards them to the lab and the source of a
// pflog line names the segment. No source translation: replies leave the lab
// host through its default route, the router, which reverses the rdr-to on
// the state of the arriving segment.
type AuxForward struct {
	// Target is the lab host address (inside 10.20.0.0/24).
	Target string
	// TCP and UDP are the forwarded destination ports.
	TCP, UDP []uint16
	// Local maps a zone name of auxZones to the router's host address on
	// that segment.
	Local map[string]string
}

// auxZone describes one segment that may carry a local aux address.
type auxZone struct {
	// prefix is the segment; the address must lie inside it.
	prefix string
	// sources is the PF source of the forward: the whole segment.
	sources string
	// reserved lists host numbers (last octet) the address must not take:
	// the router, the CPE, the AP, the Shellys, the cameras.
	reserved []int
	// pool is the DHCP pool of the segment (first, last), if any.
	pool [2]int
}

// auxZones are the segments besides the lab: the ISP LAN on the uplink
// igc0, Wi-Fi and the camera zone. The uplink's addresses .1 (CPE) and .2
// (the router) and the CPE's DHCP pool (.240-.254, IQ lan-addresses) are
// excluded; Wi-Fi keeps its router, AP, Shelly and DHCP pool addresses
// (profileDHCP); the camera zone its router and <outdoor> addresses.
var auxZones = map[string]auxZone{
	"uplink": {prefix: "192.168.1.0/24", sources: "192.168.1.0/24", reserved: []int{1, 2}, pool: [2]int{240, 254}},
	"wifi":   {prefix: "10.30.0.0/24", sources: "<wifi>", reserved: []int{1, 2, 28, 29}, pool: [2]int{100, 239}},
	"camera": {prefix: "10.40.0.0/24", sources: "10.40.0.0/24", reserved: []int{1, 11, 12, 13, 14}},
}

// auxLab is the segment of the forward's target: a lab host, not the gateway.
var auxLab = auxZone{prefix: "10.20.0.0/24", reserved: []int{1}}

// auxZoneOrder fixes the rendering order of the local forwards.
var auxZoneOrder = []string{"uplink", "wifi", "camera"}

// enabled reports whether a forward was configured.
func (a AuxForward) enabled() bool { return a.Target != "" }

// auxStage names the profiles that carry the aux forward: only lab-final,
// the live profile. Its rules rely on lab-final's if-bound states (the
// router-rollback camera check admits exactly that shape on the camera port),
// and the older profiles keep their accepted bytes for restores.
func auxStage(name string) bool { return name == labFinalProfileName }

// auxLine is one setting of the secret: its line number and its words.
type auxLine struct {
	number int
	words  []string
}

// ParseAuxForward reads the secret's line format, one setting per line, "#"
// comments and blank lines ignored:
//
//	target A.B.C.D
//	tcp P [P ...]
//	udp P [P ...]
//	<zone> A.B.C.D        (zone: uplink, wifi or camera; each optional)
//
// Errors name the line number and the problem, never a value. The parser is
// split into small functions: ./gonf has no unit tests (AGENTS.md), so each
// stays below the CRAP limit at zero coverage; the router fixture suite and
// the trial checks exercise the rendered result.
func ParseAuxForward(text string) (AuxForward, error) {
	a := AuxForward{Local: map[string]string{}}
	seen := map[string]bool{}
	for _, line := range auxLines(text) {
		if err := a.add(seen, line.words); err != nil {
			return AuxForward{}, fmt.Errorf("aux forward line %d: %w", line.number, err)
		}
	}
	if err := a.validate(); err != nil {
		return AuxForward{}, fmt.Errorf("aux forward: %w", err)
	}
	return a, nil
}

// auxLines splits the secret into settings, without comments and blank lines.
func auxLines(text string) []auxLine {
	var lines []auxLine
	for i, line := range strings.Split(text, "\n") {
		if words := strings.Fields(line); len(words) > 0 && !strings.HasPrefix(words[0], "#") {
			lines = append(lines, auxLine{i + 1, words})
		}
	}
	return lines
}

// add applies one setting; each key may appear once.
func (a *AuxForward) add(seen map[string]bool, words []string) error {
	if seen[words[0]] {
		return errors.New("duplicate key")
	}
	seen[words[0]] = true
	return a.set(words[0], words[1:])
}

// set stores the values of one key.
func (a *AuxForward) set(key string, values []string) error {
	switch key {
	case "tcp":
		return setAuxPorts(&a.TCP, values)
	case "udp":
		return setAuxPorts(&a.UDP, values)
	case "target":
		return setAuxAddress(&a.Target, values)
	}
	return a.setZone(key, values)
}

// setZone stores the local address of a known zone.
func (a *AuxForward) setZone(zone string, values []string) error {
	if _, ok := auxZones[zone]; !ok {
		return errors.New("unknown key")
	}
	var addr string
	if err := setAuxAddress(&addr, values); err != nil {
		return err
	}
	a.Local[zone] = addr
	return nil
}

// setAuxAddress takes exactly one value; validate checks it later.
func setAuxAddress(dst *string, values []string) error {
	if len(values) != 1 {
		return errors.New("needs exactly one address")
	}
	*dst = values[0]
	return nil
}

// setAuxPorts parses a nonempty list of distinct ports.
func setAuxPorts(dst *[]uint16, values []string) error {
	if len(values) == 0 {
		return errors.New("a port list may not be empty")
	}
	var ports []uint16
	for _, v := range values {
		port, err := parseAuxPort(v, ports)
		if err != nil {
			return err
		}
		ports = append(ports, port)
	}
	*dst = ports
	return nil
}

// parseAuxPort accepts a port 1-65535 that is not in seen yet.
func parseAuxPort(v string, seen []uint16) (uint16, error) {
	n, err := strconv.ParseUint(v, 10, 16)
	if err != nil || n == 0 || slices.Contains(seen, uint16(n)) {
		return 0, errors.New("ports must be distinct numbers 1-65535")
	}
	return uint16(n), nil
}

// validate checks the ports and the addresses against their segments.
func (a AuxForward) validate() error {
	if len(a.TCP)+len(a.UDP) == 0 {
		return errors.New("no tcp or udp ports")
	}
	if err := auxLab.check(a.Target); err != nil {
		return fmt.Errorf("target: %w", err)
	}
	return a.validateLocal()
}

// validateLocal checks each local address against its zone.
func (a AuxForward) validateLocal() error {
	for _, zone := range auxZoneOrder {
		if err := auxZones[zone].checkOptional(a.Local[zone]); err != nil {
			return fmt.Errorf("%s: %w", zone, err)
		}
	}
	return nil
}

// checkOptional checks an address if one is set ("" means no address).
func (z auxZone) checkOptional(raw string) error {
	if raw == "" {
		return nil
	}
	return z.check(raw)
}

// check accepts one IPv4 host address inside the zone's /24.
func (z auxZone) check(raw string) error {
	addr, err := netip.ParseAddr(raw)
	if err != nil || !addr.Is4() || !netip.MustParsePrefix(z.prefix).Contains(addr) {
		return errors.New("not an IPv4 address of its segment")
	}
	return z.allows(int(addr.As4()[3]))
}

// allows refuses the network and broadcast host numbers (0 and 255, both
// multiples of 255), the reserved ones and the DHCP pool.
func (z auxZone) allows(host int) error {
	if host%255 == 0 || slices.Contains(z.reserved, host) {
		return errors.New("a reserved address of its segment")
	}
	if z.inPool(host) {
		return errors.New("inside the segment's DHCP pool")
	}
	return nil
}

// inPool reports whether host lies in the DHCP pool. A zone without a pool
// has {0, 0}, which only covers host 0, already refused by allows.
func (z auxZone) inPool(host int) bool {
	return host >= z.pool[0] && host <= z.pool[1]
}

// appendAuxHostnames appends the /32 host aliases to the hostname.if files.
// Each follows its port's /24 line (profileFiles calls this after the zone
// gateways), so the gateway stays the port's first IPv4 address: dhcpd binds
// a port by that address (labDHCPNetwork).
func appendAuxHostnames(files map[string]string, s routerStage, data RouterProfiles) {
	if !auxRendered(s, data) {
		return
	}
	port := map[string]string{"uplink": "igc0", "wifi": s.wifi, "camera": s.camera}
	for _, zone := range auxZoneOrder {
		if addr, ok := data.Aux.Local[zone]; ok {
			files["hostname."+port[zone]] += "inet alias " + addr + " 255.255.255.255\n"
		}
	}
}

// auxRendered reports whether a stage carries the configured aux forward.
func auxRendered(s routerStage, data RouterProfiles) bool {
	return auxStage(s.name) && data.Aux.enabled()
}

// auxRules renders the aux forward's PF rules. profilePFWithIPv6 places them
// after anti-spoofing and before the camera zone's quick deny: the camera
// forward must precede that deny (router-rollback camera_deny_first admits
// exactly this shape), and quick keeps later non-quick permits for the same
// destinations (the laptop's wg2 lab ports) from taking the match and its log.
func auxRules(s routerStage, data RouterProfiles) string {
	if !auxRendered(s, data) {
		return ""
	}
	a := data.Aux
	iface := map[string]string{"uplink": "igc0", "wifi": "$wifi_if", "camera": "$cam_if"}
	rules := "# Aux forward (gonf secret triggerfish/aux/forward): logged, quick and tagged.\n" +
		"# Local host addresses forward only these ports, only from their own segment.\n"
	for _, zone := range auxZoneOrder {
		addr, ok := a.Local[zone]
		if !ok {
			continue
		}
		head := fmt.Sprintf("pass in log quick on %s inet proto %%s from %s to %s port %%s rdr-to %s",
			iface[zone], auxZones[zone].sources, addr, a.Target)
		rules += auxProtoRules(head, a)
	}
	rules += "# Routed: Wi-Fi and the wg2 laptops (earth, zen) reach the lab address on the same ports.\n"
	rules += auxProtoRules("pass in log quick on $wifi_if inet proto %s from <wifi> to "+a.Target+" port %s", a)
	rules += auxProtoRules("pass in log quick on wg2 inet proto %s from { 10.99.0.2, 10.99.0.4 } to "+a.Target+" port %s", a)
	return rules
}

// auxProtoRules renders head once per protocol with ports, adding the tag
// and state. head has two %s verbs: the protocol and the port list.
func auxProtoRules(head string, a AuxForward) string {
	rules := ""
	for _, p := range []struct {
		proto string
		ports []uint16
	}{{"tcp", a.TCP}, {"udp", a.UDP}} {
		if len(p.ports) > 0 {
			rules += fmt.Sprintf(head, p.proto, pfPorts(p.ports)) + " tag gonf_transit keep state\n"
		}
	}
	return rules
}

// pfPorts renders one port bare and several as a PF list.
func pfPorts(ports []uint16) string {
	words := make([]string, len(ports))
	for i, p := range ports {
		words[i] = strconv.Itoa(int(p))
	}
	if len(words) == 1 {
		return words[0]
	}
	return "{ " + strings.Join(words, " ") + " }"
}
