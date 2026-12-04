package triggerfish

import (
	"fmt"
	"strings"

	"github.com/snonux/conf/gonf/frontends"
)

// 4t4: the wg2 laptop (10.99.0.2) reaches the two public OpenBSD frontends'
// web ports through home, so its requests arrive from the home's public
// IPv4 egress address (the address the Gogios page admits besides wg0).
// Only lab-final carries it (wg2WebStage); the older profiles keep their
// accepted bytes.
//
//   - Permit: TCP 80 and 443 from 10.99.0.2 to exactly the frontends' public
//     IPv4 addresses, logged (pflog names the rule) and tagged gonf_transit,
//     so the shared tagged egress permit forwards it out of igc0. Nothing
//     else from wg2 reaches a public address.
//   - Translation: the lab and Wi-Fi NAT on igc0 covers only their own
//     prefixes, so the same flows get their own match rule to 192.168.1.2;
//     the CPE then translates to the home's public address as for every
//     other zone.
//
// IPv4 only: wg2 carries no IPv6 (the router and the laptop have only
// 10.99.0.0/24 on it), so the laptop's IPv6 to the frontends keeps its
// normal path. The laptop side (which flows enter wg2 at all) is
// wireguardmeshgenerator's access_networks.wg2, not gonf's.

// wg2WebPorts are the frontend ports the wg2 laptop may reach through home.
const wg2WebPorts = "{ 80, 443 }"

// wg2WebStage names the profiles carrying the wg2 web egress: lab-final.
func wg2WebStage(name string) bool { return name == labFinalProfileName }

// wg2WebDestinations is the PF list of the frontends' public IPv4
// addresses, from the frontends inventory (frontends.MustServer).
func wg2WebDestinations() string {
	addrs := []string{}
	for _, name := range []string{frontends.Standby, frontends.Master} {
		addrs = append(addrs, frontends.MustServer(name).IPv4)
	}
	return "{ " + strings.Join(addrs, ", ") + " }"
}

// wg2WebNAT is the igc0 translation of the wg2 web flows; pfHeader places
// it after the lab/Wi-Fi translation, before every quick rule.
func wg2WebNAT(s routerStage) string {
	if !wg2WebStage(s.name) {
		return ""
	}
	return fmt.Sprintf("match out on igc0 inet proto tcp from 10.99.0.2 to %s port %s nat-to 192.168.1.2\n",
		wg2WebDestinations(), wg2WebPorts)
}

// wg2WebRules is the logged wg2 permit; profilePFWithIPv6 places it after
// the laptop's other wg2 permits. Like them it is not quick: no later rule
// matches a public destination from wg2.
func wg2WebRules(s routerStage) string {
	if !wg2WebStage(s.name) {
		return ""
	}
	return "# 4t4: the wg2 laptop reaches only the public frontends' web ports, through the igc0 NAT.\n" +
		fmt.Sprintf("pass in log on wg2 inet proto tcp from 10.99.0.2 to %s port %s tag gonf_transit keep state\n",
			wg2WebDestinations(), wg2WebPorts)
}
