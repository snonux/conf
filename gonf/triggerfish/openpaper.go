package triggerfish

import (
	"fmt"
	"regexp"

	"git.buetow.org/conf/gonf/openpaper"
)

// macOctets is a lowercase Ethernet address as dhcpd.leases prints it.
var macOctets = regexp.MustCompile(`^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)

// openPaperFrameRules lets the two reserved frame addresses reach pi0 and
// pi1 on TCP/80. lab-final only. shellyControllerRules is copied into every
// profile, so this rule cannot live there or the older profiles would
// change. ifBoundStates appends (if-bound); do not write it here. The
// tagged packet is forwarded by "pass out inet tagged gonf_transit". The
// only NAT is "match out on igc0", so the Pi sees the frame's 10.30 address.
func openPaperFrameRules(s routerStage) string {
	if s.name != labFinalProfileName {
		return ""
	}
	return fmt.Sprintf(
		"pass in log on $wifi_if inet proto tcp from { %s, %s } to { %s, %s } port 80 tag gonf_transit keep state\n",
		openpaper.Frame1, openpaper.Frame2, openpaper.Pi0, openpaper.Pi1)
}

// validateOpenPaperReservations refuses a half-filled or mistyped MAC pair.
// Both empty is the current state: the frames had not joined Wi-Fi, so
// there is nothing honest to put in a host statement.
func validateOpenPaperReservations() error {
	a, b := openpaper.Frame1MAC, openpaper.Frame2MAC
	if a == "" && b == "" {
		return nil
	}
	if !macOctets.MatchString(a) || !macOctets.MatchString(b) {
		return fmt.Errorf("openpaper: both frame MACs must be lowercase addresses from dhcpd.leases")
	}
	return nil
}

// openPaperReservations renders dhcpd host statements for lab-final only,
// and only once both MACs are known. An empty return leaves dhcpd.conf
// byte-identical. Callers must already be on lab-final; this function does
// not check the profile, so it cannot leak into another one by accident
// when the caller does.
func openPaperReservations() string {
	if openpaper.Frame1MAC == "" && openpaper.Frame2MAC == "" {
		return ""
	}
	return fmt.Sprintf(`# OpenPaper L frames. MACs copied from dhcpd.leases; addresses match the PF permit.
host openpaper-l-1 { hardware ethernet %s; fixed-address %s; }
host openpaper-l-2 { hardware ethernet %s; fixed-address %s; }
`, openpaper.Frame1MAC, openpaper.Frame1, openpaper.Frame2MAC, openpaper.Frame2)
}
