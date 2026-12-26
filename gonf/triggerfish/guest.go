package triggerfish

import "strings"

// The Rocky guest assistants is a k3s-down fallback on triggerfish. It sits
// on the lab bridge so it can hold a normal lab address. Older router
// profiles stay byte-identical: only lab-final renders the bridge, the
// guest PF permits and the DHCP reservation.
const (
	assistantsGuest = "assistants"
	assistantsAddr  = "10.20.0.129"
	assistantsMAC   = "fe:e1:bb:d1:51:48"
	assistantsTap   = "tap0"
	labBridge       = "bridge0"
)

// labBridgeHostname is hostname.bridge0: igc1 keeps the lab addresses, and
// the bridge only joins that port to the guest tap.
func labBridgeHostname() string {
	return "add igc1\nup\n"
}

// labGuestDHCP reserves the guest's pinned MAC. The lab subnet denies
// unknown clients, so the guest's DHCP request gets this address only.
func labGuestDHCP() string {
	return "host " + assistantsGuest + " { hardware ethernet " + assistantsMAC +
		"; fixed-address " + assistantsAddr + "; }\n"
}

// labGuestAntiSpoof lets the lab prefix arrive on igc1 or on the guest tap.
// The shared anti-spoof line admits it on igc1 only, which would drop the
// guest before any permit ran. A missing line is left unchanged so
// validation fails instead of widening the policy.
func labGuestAntiSpoof(pf string) string {
	old := "block drop in quick on ! igc1 inet from 10.20.0.0/24 to any\n"
	// pf.conf rejects a negated interface list, so name the other ports.
	// The tap spoof block is not quick: a Discover is sourced from 0.0.0.0,
	// and PF cannot negate an address list. The later tap DHCP permit is
	// the last match for that request. A pass on tap0 cannot sit this
	// early: camera_deny_first treats tap0 as able to match the camera port.
	new := "block drop in quick on { igc0 igc2 igc3 wg2 } inet from 10.20.0.0/24 to any\n" +
		"block drop in on " + assistantsTap + " inet from ! " + assistantsAddr + " to any\n"
	return strings.Replace(pf, old, new, 1)
}

// labGuestPF permits the bridged guest. PF filters a frame once in on the
// receiving member and once out on the member it leaves by, so both sides
// of each lab flow need a pass. ifBoundStates adds the if-bound state.
func labGuestPF() string {
	tap, addr := assistantsTap, assistantsAddr
	return "# assistants guest on " + labBridge + ": PF filters the bridged lab frames.\n" +
		"pass in on igc1 inet from <lab> to " + addr + " keep state\n" +
		"pass out on " + tap + " inet from <lab> to " + addr + " keep state\n" +
		"pass in on " + tap + " inet from " + addr + " to <lab> keep state\n" +
		"pass out on igc1 inet from " + addr + " to <lab> keep state\n" +
		"pass in on " + tap + " inet from " + addr + " to 10.20.0.1 keep state\n" +
		"pass in on " + tap + " inet from " + addr + " to ! <nonpublic> tag gonf_transit keep state\n" +
		"pass in on " + tap + " inet from " + addr + " to 10.99.0.0/24 keep state\n" +
		"pass out on wg2 inet from " + addr + " to 10.99.0.0/24 keep state\n" +
		"pass out on " + tap + " inet from 10.20.0.1 to " + addr + " keep state\n" +
		"pass in on " + tap + " inet proto udp from any port 68 to { 255.255.255.255, 10.20.0.1 } port 67 keep state\n" +
		"pass out on " + tap + " inet proto udp from 10.20.0.1 port 67 to any port 68 keep state\n"
}
