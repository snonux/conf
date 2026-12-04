package frontends

import (
	"errors"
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
// names only the line number, never the value. The steps are small helpers
// (sourceLines, parseAllowedSource) so each stays simple without tests in
// this tree (conf AGENTS.md: no *_test.go under ./gonf).
func gogiosAllowedSources(content string) ([]string, error) {
	var sources []string
	for _, line := range sourceLines(content) {
		source, err := parseAllowedSource(line.text)
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", gogiosAllowedSourcesSecret, line.number, err)
		}
		sources = append(sources, source)
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf("%s: no allowed source", gogiosAllowedSourcesSecret)
	}
	return sources, nil
}

// sourceLine is one non-empty line of the secret, with its 1-based number.
type sourceLine struct {
	number int
	text   string
}

// sourceLines returns content's lines without comments ("#" to the end of
// the line) and surrounding blanks, skipping lines left empty.
func sourceLines(content string) []sourceLine {
	var lines []sourceLine
	for index, line := range strings.Split(content, "\n") {
		if text := strings.TrimSpace(stripComment(line)); text != "" {
			lines = append(lines, sourceLine{number: index + 1, text: text})
		}
	}
	return lines
}

// stripComment returns line up to its first "#".
func stripComment(line string) string {
	if comment := strings.IndexByte(line, '#'); comment >= 0 {
		return line[:comment]
	}
	return line
}

// parseAllowedSource returns text as a relayd "from" operand: a prefix
// masked to its network, or a plain address. A zoned address (fe80::1%em0)
// is refused; the error never repeats the value.
func parseAllowedSource(text string) (string, error) {
	if prefix, err := netip.ParsePrefix(text); err == nil {
		return prefix.Masked().String(), nil
	}
	address, err := netip.ParseAddr(text)
	if err != nil || address.Zone() != "" {
		return "", errors.New("not an IP address or prefix")
	}
	return address.String(), nil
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
