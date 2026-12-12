// Package openpaper is the single source for the two OpenPaper L frame
// addresses. The lab-final PF permit and the CGI allowlist on pi0/pi1 are
// both rendered from Frame1 and Frame2. DHCP host statements are not: they
// need the frames' Ethernet addresses, and those stay empty until both
// frames have joined Wi-Fi and the MACs are copied from dhcpd.leases.
package openpaper

// Frame1 and Frame2 are outside the Wi-Fi DHCP pool 10.30.0.100–239 and
// outside the router (.1), the AP (.2), the Shellys (.28, .29) and the aux
// alias (.87). On 2026-12-12 neither address was in dhcpd.leases or the
// igc2 ARP table, and neither answered a ping from triggerfish.
const (
	Frame1 = "10.30.0.30"
	Frame2 = "10.30.0.31"
)

// Pi0 and Pi1 are the bozohttpd hosts the frames are allowed to reach.
const (
	Pi0 = "10.20.0.125"
	Pi1 = "10.20.0.126"
)

// Frame1MAC and Frame2MAC are the frames' Ethernet addresses, lowercase,
// from dhcpd.leases. Both empty means "not known yet": no host statement is
// rendered, and nothing here is invented. Fill both together.
const (
	Frame1MAC = ""
	Frame2MAC = ""
)

// AllowFile is the CGI allowlist. The CGI ignores a '#' line and compares
// REMOTE_ADDR to the remaining lines as plain strings.
func AllowFile() string {
	return "# Reserved OpenPaper L frames. The lab-final PF rule uses this pair.\n" +
		Frame1 + "\n" +
		Frame2 + "\n"
}
