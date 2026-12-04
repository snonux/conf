package frontends

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/snonux/conf/gonf/paths"
)

// Access to the Gogios report (task or4, user decision 2026-12-04). Two ways
// in, nothing else:
//
//   - wg0: httpd's wg0-only listener (httpd.conf.tmpl, GogiosWG0), read by
//     the peer's Gogios, f3sctl on pi0/pi1 and wg0 clients;
//   - the public gogios.buetow.org names (and www./standby.), which relayd
//     passes only from the sources below: the home's public egress
//     addresses, so every device at home and the laptop on wg2 (routed
//     through the home router) can read them. Every other client gets
//     relayd's own 403. The report left the self tree that the frontend
//     FQDNs list (gogiosReportDir), so no other name or path serves it.
//
// relayd's filter rules match the client address ("from address[/prefix]",
// relayd.conf(5)); PF and httpd stay as they are.

// gogiosAllowedSourcesSecret is the git-ignored controller file with the
// home's public egress addresses: one IPv4/IPv6 address or prefix per line
// ("#" starts a comment). This repository is public, so the addresses live
// only there (gonf/secrets/README.md). When the home address changes,
// update the file and apply frontends_relayd; the wg0 readers do not depend
// on it.
var gogiosAllowedSourcesSecret = paths.FrontendSecret("gogios/allowed-sources")

// gogiosAllowedSources parses the secret's content into relayd "from"
// operands: addresses as such, prefixes masked to their network. An empty
// list or a line that is neither an address nor a prefix is an error that
// names only the line number, never the value.
func gogiosAllowedSources(content string) ([]string, error) {
	var sources []string
	for number, line := range strings.Split(content, "\n") {
		if comment := strings.IndexByte(line, '#'); comment >= 0 {
			line = line[:comment]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if prefix, err := netip.ParsePrefix(line); err == nil {
			sources = append(sources, prefix.Masked().String())
			continue
		}
		address, err := netip.ParseAddr(line)
		if err != nil || address.Zone() != "" {
			return nil, fmt.Errorf("%s line %d: not an IP address or prefix", gogiosAllowedSourcesSecret, number+1)
		}
		sources = append(sources, address.String())
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf("%s: no allowed source", gogiosAllowedSourcesSecret)
	}
	return sources, nil
}

// relaydGogiosRoute is one relayd pass rule for a Gogios report name from
// one allowed source.
type relaydGogiosRoute struct {
	Host   string
	Source string
}

// relaydGogiosRoutes pairs every prefixed gogiosHost name with every
// allowed source.
func relaydGogiosRoutes(data webConfigData) []relaydGogiosRoute {
	var routes []relaydGogiosRoute
	for _, host := range prefixed(data.Prefixes, gogiosHost) {
		for _, source := range data.GogiosSources {
			routes = append(routes, relaydGogiosRoute{Host: host, Source: source})
		}
	}
	return routes
}
