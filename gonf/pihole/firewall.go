package pihole

import (
	"fmt"
	"strings"

	"github.com/snonux/conf/gonf/hostfirewall"
	"github.com/snonux/conf/gonf/paths"
	"github.com/snonux/conf/gonf/rocky"
	. "github.com/snonux/gonf/api"
)

// Firewall stages the Pi source guard alongside the existing firewalld policy.
type Firewall struct{ RequiresRoot }

// OptsStage excludes firewall staging from ordinary Pi-hole deployments.
func (Firewall) OptsStage() TaskOptions { return TaskOptions{Operational()} }

// Stage installs a candidate and guarded firewall activation tools without loading rules.
//
// A host marked rocky.StatusHost.Aux gets the rules of its secret
// pis/<host>/aux/guard.nft early in its chain, before the general lab rule;
// for every other host the candidate is byte for byte what it was before.
// Each rule line must start with "ip daddr <the host's extra address> " and
// may not contain ";", "{" or "}" outside a set, so one line is one rule for
// that address: a line could otherwise end the chain and add other tables.
func (Firewall) Stage() {
	EachHostNamed(func(host string, h rocky.StatusHost) {
		extra := ""
		if rules, ok := rocky.AuxSecret(host, h, "guard.nft"); ok {
			addr, ok := rocky.AuxAddress(host, h)
			if !ok {
				return
			}
			if err := checkGuardRules(rules, addr); err != nil {
				Refuse("File", "/etc/f3s-firewall/candidate.nft", fmt.Errorf("pis/%s/aux/guard.nft: %w", host, err))
				return
			}
			extra = strings.TrimRight(rules, "\n")
		}
		hostfirewall.Stage(hostfirewall.Profile{
			Interface: "eth0",
			Rules:     paths.GonfAsset("pihole", "firewall/f3s-guard.nft"),
			Extra:     extra,
		})
	})
}

// checkGuardRules accepts only single rules for the host's extra address.
// Braces may only open and close one set ("dport { 21, 22 }") on a line.
func checkGuardRules(rules, addr string) error {
	prefix := "ip daddr " + addr + " "
	for _, line := range strings.Split(strings.TrimRight(rules, "\n"), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, prefix) {
			return fmt.Errorf("a line does not start with %q", prefix)
		}
		open, close := strings.Count(line, "{"), strings.Count(line, "}")
		if strings.Contains(line, ";") || open != close || open > 1 ||
			(open == 1 && strings.Index(line, "{") > strings.Index(line, "}")) {
			return fmt.Errorf("a line is not one rule (no \";\", at most one { } set)")
		}
	}
	return nil
}
