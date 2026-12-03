package etchosts

import (
	"fmt"
	"net/netip"
	"regexp"
	"strings"

	. "github.com/snonux/gonf/api"

	"github.com/snonux/conf/gonf/paths"
)

// An inventory host marked aux (lanHost.aux) has an extra lab address with
// an extra host-local name. Both values live in gonf secrets, not in this
// public repository: pis/<host>/aux/address (the address rocky.Aux puts on
// the host) and pis/<host>/aux/name (one <label>.lan.buetow.org name).
//
// The name is published only to lab-side resolvers and hosts files: the lab
// view's hosts rows (LANLines, so the f-, r-, rocky hosts and the Pis), the
// Pi-hole host records (PiHoleHostRecords) and the router's unbound
// fragment (UnboundLocalData). In both resolvers it is one row among the
// whole fleet's. The upstream and VPN views, so the frontends' hosts file,
// the authoritative NSD records, the router's and the laptop's /etc/hosts
// and every generated file in this repository, never carry it.
//
// The full name and the address are both long enough for gonf's secret
// scan, so every op whose content carries the row is marked sensitive and
// stays out of previews and logs.

// auxDomain is the only domain an extra name may use.
const auxDomain = ".lan.buetow.org"

// auxLabel is the single DNS label in front of auxDomain.
var auxLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// labSubnet is the only subnet an extra address may use: lab-side
// resolvers answer for it.
var labSubnet = netip.MustParsePrefix("10.20.0.0/24")

// auxName is the extra name and address of one aux host.
type auxName struct {
	fqdn, short string
	addr        netip.Addr
}

// auxEntry reads the extra address and name of an inventory host marked
// aux (auxAddress, auxFQDN). The secrets are required (MustSecret): a
// controller without them, such as a fresh clone, fails the recording
// instead of publishing hosts files and DNS records without the row. A bad
// value refuses the recording. In both cases ok is false and the caller
// leaves the row out of the failed plan; unlike a malformed public
// inventory row this never panics.
func auxEntry(host string) (auxName, bool) {
	addr, ok := auxAddress(host)
	if !ok {
		return auxName{}, false
	}
	fqdn, short, ok := auxFQDN(host)
	if !ok {
		return auxName{}, false
	}
	return auxName{fqdn: fqdn, short: short, addr: addr}, true
}

// auxAddress reads pis/<host>/aux/address and refuses a value that is not
// one IPv4 address in the lab subnet.
func auxAddress(host string) (netip.Addr, bool) {
	raw := MustSecret(paths.PiAuxSecret(host, "address"))
	if raw == "" {
		return netip.Addr{}, false // MustSecret has already failed the recording
	}
	addr, ok := labIPv4(raw)
	if !ok {
		Refuse("File", "etchosts-aux", fmt.Errorf("pis/%s/aux/address is not one lab IPv4 address", host))
	}
	return addr, ok
}

// labIPv4 parses raw (surrounding whitespace trimmed) as one IPv4 address
// in labSubnet.
func labIPv4(raw string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	return addr, err == nil && addr.Is4() && labSubnet.Contains(addr)
}

// auxFQDN reads pis/<host>/aux/name and returns it with its single label;
// it refuses a value that is not one <label>.lan.buetow.org name.
func auxFQDN(host string) (fqdn, short string, ok bool) {
	raw := MustSecret(paths.PiAuxSecret(host, "name"))
	if raw == "" {
		return "", "", false // MustSecret has already failed the recording
	}
	fqdn = strings.TrimSpace(raw)
	short, found := strings.CutSuffix(fqdn, auxDomain)
	if !found || !auxLabel.MatchString(short) {
		Refuse("File", "etchosts-aux", fmt.Errorf("pis/%s/aux/name is not one <label>%s name", host, auxDomain))
		return "", "", false
	}
	return fqdn, short, true
}

// row is the hosts row of the extra name, in the fleet's shape: the short
// name, the .lan name and the full name. It has no .new or .lan6 alias.
func (a auxName) row() string {
	return a.addr.String() + " " + a.short + " " + a.short + ".lan " + a.fqdn
}

// auxRows is the hosts row of an aux host's extra name in the lab view, and
// nothing for every other host or view.
func auxRows(h lanHost, view routerView) []string {
	if !h.aux || view != labView {
		return nil
	}
	if a, ok := auxEntry(h.name); ok {
		return []string{a.row()}
	}
	return nil
}
