// Package frontends holds the shared, source-controlled frontend topology used
// by the migrated OpenBSD configuration tasks and their templates.
package frontends

import (
	"fmt"
	"strings"
)

const (
	// Domain is the DNS suffix for the two public OpenBSD frontend hosts.
	Domain = "buetow.org"

	// Master and Standby name the two frontend roles used by public service
	// records. Which one is active is not fixed: both frontends are
	// independent NSD masters, and dns-failover.ksh alternates the active
	// role weekly (Master in odd UTC weeks, Standby in even ones) and fails
	// over to the healthy one (KISS HA). Master is also the publisher's
	// DEFAULT_ROLE.
	Master  = "fishfinger"
	Standby = "blowfish"

	// gogiosHost publishes the Gogios report. Unlike every other site,
	// relayd passes it (and its www./standby. names) only from the
	// allowed sources (gogiosAllowedSources, task or4).
	gogiosHost = "gogios.buetow.org"
)

// Server is the stable per-frontend data that Rex previously derived from its
// %ips map. gonf/cluster attaches each frontend's Server as host data
// (WithData), which the tasks read with EachHost; it is also suitable for
// WithTemplateData.
type Server struct {
	Name string
	FQDN string
	IPv4 string
	IPv6 string
}

// WireGuardAddress is a frontend-visible WireGuard peer address.
type WireGuardAddress struct {
	Name string
	IPv4 string
	IPv6 string
}

// Data is the shared collection data consumed by frontend configuration
// templates. All fields are JSON-compatible for WithTemplateData.
type Data struct {
	Domain         string
	Prefixes       []string
	AcmeHosts      []string
	F3SHosts       []string
	GarageBuckets  []string
	DNSZones       []string
	DNSZonesRemove []string
}

var servers = map[string]Server{
	"blowfish": {
		Name: "blowfish",
		FQDN: "blowfish." + Domain,
		IPv4: "23.88.35.144",
		IPv6: "2a01:4f8:c17:20f1::42",
	},
	"fishfinger": {
		Name: "fishfinger",
		FQDN: "fishfinger." + Domain,
		IPv4: "46.23.94.99",
		IPv6: "2a03:6000:6f67:624::99",
	},
}

var prefixes = []string{"", "www.", "standby."}

var f3sHosts = []string{
	"f3s.buetow.org",
	"ychat.f3s.buetow.org",
	"player.f3s.buetow.org",
	"player-test.f3s.buetow.org",
	"xplayer.f3s.buetow.org",
	"navidrome.f3s.buetow.org",
	"code.f3s.buetow.org",
	"immich.f3s.buetow.org",
	"keybr.f3s.buetow.org",
	"anki.f3s.buetow.org",
	"bag.f3s.buetow.org",
	"flux.f3s.buetow.org",
	"garage.f3s.buetow.org",
	"radicale.f3s.buetow.org",
	"syncthing.f3s.buetow.org",
	"term.f3s.buetow.org",
	"assistants.f3s.buetow.org",
	"ntfy.f3s.buetow.org",
	"koreader.f3s.buetow.org",
	"filebrowser.f3s.buetow.org",
	"eye.f3s.buetow.org",
	"webdav.f3s.buetow.org",
	"pkgrepo.f3s.buetow.org",
	"goprecords.f3s.buetow.org",
	"bgtutor-mcp.f3s.buetow.org",
	"ipv6test.f3s.buetow.org",
	"ipv4.ipv6test.f3s.buetow.org",
	"ipv6.ipv6test.f3s.buetow.org",
}

var garageBuckets = []string{"taskwarrior", "quicklog", "comicredr", "comicredr-test", "turbolaunch", "turbolaunch-test"}

// garageNodes are the Garage cluster members (cluster.NameGarage in
// gonf/cluster, which this package cannot import without a cycle). Gogios
// checks each one's admin /health endpoint over WireGuard (addGarageChecks).
var garageNodes = []string{"f0", "f1", "f2"}

// Per-site exceptions to the default site policy (see SiteFor). A site
// without an entry is served over HTTPS on 443 by relayd's generic routing,
// and its HTTPS check accepts any non-error status.
var (
	// siteHTTPSPorts are sites relayd serves on a dedicated TLS port.
	siteHTTPSPorts = map[string]string{"code.f3s.buetow.org": "2443"}
	// siteHTTPSStatus is the status line an HTTPS check must see, for sites
	// that answer an anonymous request with an error by design.
	siteHTTPSStatus = map[string]string{
		"player.f3s.buetow.org":  "HTTP/1.1 401",
		"xplayer.f3s.buetow.org": "HTTP/1.1 401",
		"webdav.f3s.buetow.org":  "HTTP/1.1 401",
		// term's Traefik basicAuth rejects an anonymous request.
		"term.f3s.buetow.org": "HTTP/1.1 401",
		"ntfy.f3s.buetow.org":     "HTTP/1.1 200",
		"koreader.f3s.buetow.org": "HTTP/1.1 412",
		"anki.f3s.buetow.org":     "HTTP/1.1 404",
		"pkgrepo.f3s.buetow.org":  "HTTP/1.1 404",
		// bgtutor serves only /mcp (token required) and /healthz.
		"bgtutor-mcp.f3s.buetow.org": "HTTP/1.1 404",
		// relayd admits the Gogios report names only from the home egress
		// addresses (task or4); the checking frontend is not one of them.
		// relayd answers its own denial with HTTP/1.0.
		gogiosHost: "HTTP/1.0 403",
	}
	// siteHTTPSPaths are the paths HTTPS checks request instead of /. The
	// push relay's ingress routes only its topics and /v1/health; Traefik
	// itself answers 404 on /, also when the relay is down (task af5).
	siteHTTPSPaths = map[string]string{"ntfy.f3s.buetow.org": "/v1/health"}
	// sitesOffCluster are f3s names whose backend is not in k3s. They stay
	// up, and stay checked, while the cluster is taken down (task qf5).
	sitesOffCluster = map[string]bool{"eye.f3s.buetow.org": true}
	// sitesWithoutHTTPSCheck are served but not HTTPS-checked (ychat speaks
	// its own protocol behind the TLS relay).
	sitesWithoutHTTPSCheck = map[string]bool{"ychat.f3s.buetow.org": true}
	// siteRelaydUpstreams are f3s sites relayd forwards to a dedicated
	// table instead of its generic f3s routing.
	siteRelaydUpstreams = map[string]string{
		"f3s.buetow.org":          "f3s_static_proxy",
		"anki.f3s.buetow.org":     "f3s_anki",
		// motionEye runs on pi2 (gonf motioneye), not in k3s, so eye
		// goes straight to pi2's wg0 address and stays up while f3s is off.
		"eye.f3s.buetow.org": "f3s_eye",
	}
)

var acmeHosts = []string{
	"buetow.org",
	"git.buetow.org",
	"paul.buetow.org",
	// blog.buetow.org only redirects to foo.zone (httpd.conf.tmpl); it
	// needs its certificates and relayd routes like the other redirect
	// names. On 2026-01-21 a merge resolution (76898fe) kept two Rexfile
	// @acme_hosts lists and the later one, without it, won; 3c17bcf then
	// deleted the dead one. So it dropped out by accident and its
	// certificates expired in April 2026 (task ft4).
	"blog.buetow.org",
	// Joern preview DNS is intentionally fixed to blowfish (standby to
	// fishfinger); the existing manual DNS entries keep that preview policy.
	"joern.buetow.org",
	"dory.buetow.org",
	"ecat.buetow.org",
	"znc.buetow.org",
	"dtail.dev",
	"foo.zone",
	"stats.foo.zone",
	"irregular.ninja",
	"alt.irregular.ninja",
	"snonux.foo",
	gogiosHost,
	"blowfish.buetow.org",
	"fishfinger.buetow.org",
}

var dnsZones = []string{"buetow.org", "dtail.dev", "foo.zone", "irregular.ninja", "snonux.foo"}

var wireGuardAddresses = []WireGuardAddress{
	{Name: "blowfish", IPv4: "192.168.2.110", IPv6: "fd42:beef:cafe:2::110"},
	{Name: "fishfinger", IPv4: "192.168.2.111", IPv6: "fd42:beef:cafe:2::111"},
	{Name: "r0", IPv4: "192.168.2.120", IPv6: "fd42:beef:cafe:2::120"},
	{Name: "r1", IPv4: "192.168.2.121", IPv6: "fd42:beef:cafe:2::121"},
	{Name: "r2", IPv4: "192.168.2.122", IPv6: "fd42:beef:cafe:2::122"},
	{Name: "rocky", IPv4: "192.168.2.123", IPv6: "fd42:beef:cafe:2::123"},
	{Name: "f0", IPv4: "192.168.2.130", IPv6: "fd42:beef:cafe:2::130"},
	{Name: "f1", IPv4: "192.168.2.131", IPv6: "fd42:beef:cafe:2::131"},
	{Name: "f2", IPv4: "192.168.2.132", IPv6: "fd42:beef:cafe:2::132"},
	{Name: "pi0", IPv4: "192.168.2.203", IPv6: "fd42:beef:cafe:2::203"},
	{Name: "pi1", IPv4: "192.168.2.204", IPv6: "fd42:beef:cafe:2::204"},
	{Name: "pi2", IPv4: "192.168.2.206", IPv6: "fd42:beef:cafe:2::206"},
	{Name: "pi3", IPv4: "192.168.2.207", IPv6: "fd42:beef:cafe:2::207"},
	{Name: "earth", IPv4: "192.168.2.200", IPv6: "fd42:beef:cafe:2::200"},
	{Name: "pixel7pro", IPv4: "192.168.2.201", IPv6: "fd42:beef:cafe:2::201"},
}

// standaloneWireGuardAddresses are mesh peers (wireguardmeshgenerator.yaml)
// kept out of wireGuardAddresses on purpose, so they stay out of the
// frontends' own /etc/hosts (Maintenance.WireGuardHosts). f3 is the
// standalone bhyve host (not a k3s node): the f3s hosts resolve it via
// gonf/etchosts, and the frontends only ping it by address (addPingChecks)
// so a broken f3<->gateway tunnel cannot go unnoticed again. This is the one
// place f3's wg0 addresses are written down.
var standaloneWireGuardAddresses = []WireGuardAddress{
	{Name: "f3", IPv4: "192.168.2.133", IPv6: "fd42:beef:cafe:2::133"},
}

// Site is one public name of the topology together with the policy every
// consumer derives from it: certificates (acme.go), relayd routing (web.go),
// DNS records (maildns.go) and Gogios checks (monitoring.go). Adding a site,
// f3s service or Garage bucket to the lists above is the only edit needed;
// the exceptions live in the site* tables.
type Site struct {
	Name string
	// Family is 4 or 6 for an ipv4./ipv6. name that resolves over one
	// address family only; such a name is an alternative name of its
	// parent site's certificate, never a certificate or check target of its
	// own apart from its plain HTTP check. It is 0 for a dual-stack name.
	Family int
	// FrontendHost marks a frontend's own FQDN: a host certificate, with no
	// www./standby. variants and no site checks.
	FrontendHost bool
	// F3S marks a site served by the f3s cluster; its checks pause while
	// the cluster is deliberately taken down. False for sitesOffCluster.
	F3S bool
	// HTTPSPort is the dedicated TLS port, "" for 443.
	HTTPSPort string
	// HTTPSPath is the path the HTTPS check requests, "" for /.
	HTTPSPath string
	// HTTPSStatus is the status line the HTTPS check expects, "" for any.
	HTTPSStatus string
	// HTTPSCheck is false for a site that is served but not HTTPS-checked.
	HTTPSCheck bool
	// RelaydUpstream is the relayd table a dedicated f3s route forwards to,
	// "" when the generic routing applies.
	RelaydUpstream string
}

// SiteFor returns the policy of name, derived from the topology lists and
// the site* exception tables. It does not check that name is listed: a name
// outside the lists gets the default policy (dual-stack, not f3s, port 443,
// any HTTPS status, HTTPS-checked, generic routing), and callers pass only
// topology names (Sites, F3SHosts).
func SiteFor(name string) Site {
	site := Site{
		Name:           name,
		F3S:            contains(TemplateData().F3SHosts, name) && !sitesOffCluster[name],
		HTTPSPort:      siteHTTPSPorts[name],
		HTTPSPath:      siteHTTPSPaths[name],
		HTTPSStatus:    siteHTTPSStatus[name],
		HTTPSCheck:     !sitesWithoutHTTPSCheck[name],
		RelaydUpstream: siteRelaydUpstreams[name],
	}
	switch {
	case strings.HasPrefix(name, "ipv4."):
		site.Family = 4
	case strings.HasPrefix(name, "ipv6."):
		site.Family = 6
	}
	for _, server := range servers {
		if name == server.FQDN {
			site.FrontendHost = true
		}
	}
	// Garage answers anonymous S3 requests with 403, and every bucket is a
	// virtual-host site of the one Garage upstream.
	if name == "garage.f3s.buetow.org" || strings.HasSuffix(name, ".garage.f3s.buetow.org") {
		site.HTTPSStatus = "HTTP/1.1 403"
		site.RelaydUpstream = "garage"
	}
	return site
}

// Sites returns the policy of every ACME host, in topology order: the
// public sites, the frontend FQDNs, then the f3s services and buckets.
func Sites() []Site {
	hosts := TemplateData().AcmeHosts
	sites := make([]Site, 0, len(hosts))
	for _, host := range hosts {
		sites = append(sites, SiteFor(host))
	}
	return sites
}

// ServerFor returns one frontend's stable addressing data.
func ServerFor(name string) (Server, bool) {
	server, ok := servers[name]
	return server, ok
}

// MustServer returns one frontend's stable addressing data. An unknown name
// is a programmer error in static consumer inventory, so it panics rather
// than reporting a declaration error: servers is a compile-time map and
// every caller passes a package constant (Master, Standby) or
// a literal server name (gonf/cluster), never recipe or input data, so no
// recipe run or input file can reach the panic (see gonf's AGENTS.md,
// "Registration-time contract"). A lookup driven by input data would use
// ServerFor instead and report its own declaration error.
func MustServer(name string) Server {
	server, ok := ServerFor(name)
	if !ok {
		panic(fmt.Sprintf("unknown frontend server %q", name))
	}
	return server
}

// TemplateData returns independent slices so callers may safely derive a
// task-specific template payload without mutating the shared topology.
func TemplateData() Data {
	f3s := append([]string(nil), f3sHosts...)
	for _, bucket := range garageBuckets {
		f3s = append(f3s, bucket+".garage.f3s.buetow.org")
	}
	acme := append([]string(nil), acmeHosts...)
	acme = append(acme, f3s...)
	return Data{
		Domain:         Domain,
		Prefixes:       append([]string(nil), prefixes...),
		AcmeHosts:      acme,
		F3SHosts:       f3s,
		GarageBuckets:  append([]string(nil), garageBuckets...),
		DNSZones:       append([]string(nil), dnsZones...),
		DNSZonesRemove: []string{},
	}
}

// WireGuardAddresses returns independent peer rows for /etc/hosts and
// monitoring configuration.
func WireGuardAddresses() []WireGuardAddress {
	return append([]WireGuardAddress(nil), wireGuardAddresses...)
}

// StandaloneWireGuardAddresses returns independent rows for the mesh peers
// kept out of WireGuardAddresses (see standaloneWireGuardAddresses): pinged
// by the frontends, resolved only by the f3s hosts.
func StandaloneWireGuardAddresses() []WireGuardAddress {
	return append([]WireGuardAddress(nil), standaloneWireGuardAddresses...)
}

// wireGuardAddressFor returns host's row of the WireGuard inventory (a
// frontend's or a Garage node's). A host without a row is returned as an
// error for the caller to report (Refuse, or a panic for static lists such
// as garageNodes); either way the recording fails before any SSH connection.
func wireGuardAddressFor(host string) (WireGuardAddress, error) {
	for _, peer := range wireGuardAddresses {
		if peer.Name == host {
			return peer, nil
		}
	}
	return WireGuardAddress{}, fmt.Errorf("no WireGuard address for host %q", host)
}

// WireGuardHostLines returns the legacy /etc/hosts rows in their established
// IPv4-then-IPv6 order, "IP fqdn short", for the shared peers followed by
// extra. Consumers append these lines instead of replacing
// administrator-owned host entries. extra is for hosts that resolve peers
// kept out of wireGuardAddresses (StandaloneWireGuardAddresses, passed by
// gonf/etchosts); it is the one
// implementation of the row format.
func WireGuardHostLines(extra ...WireGuardAddress) []string {
	peers := append(WireGuardAddresses(), extra...)
	lines := make([]string, 0, len(peers)*2)
	for _, peer := range peers {
		lines = append(lines, peer.IPv4+" "+peer.Name+".wg0.wan.buetow.org "+peer.Name+".wg0")
	}
	for _, peer := range peers {
		lines = append(lines, peer.IPv6+" "+peer.Name+".wg0.wan.buetow.org "+peer.Name+".wg0")
	}
	return lines
}
