package frontends

import (
	"fmt"

	"git.buetow.org/conf/gonf/paths"
	. "git.buetow.org/gonf/api"
)

// statusFilePlugin reads a host's status file over WireGuard
// (frontends/scripts/check-status-file.pl; the file is written by
// gonf/rocky/assets/pi-status and served on port 8008, task tr4). It uses
// only base perl modules: fishfinger has no python3.
const statusFilePlugin = "/usr/local/bin/check_status_file"

// statusFileHosts serve a status file on their wg0 address. The frontends
// connect out to them; pf.conf.tpl's <wg_status_hosts> only blocks the
// hosts' own connections in, apart from ping.
var statusFileHosts = []string{"pi2", "pi3"}

// installStatusFilePlugin installs check_status_file for the checks below.
func installStatusFilePlugin() Resource {
	return InstallFile(statusFilePlugin, paths.FrontendAsset("scripts/check-status-file.pl"), RootExec)
}

// addStatusFileChecks adds "Check Status Health <host>" and "Check Status
// Alerts <host>" for every status host. The Gogios pages are public, so the
// names and the plugin's fixed reason words say nothing about what the
// host's items or alerts are.
//
// Both are Immediate (Gogios 1.8.0): a transition into CRITICAL mails at
// once, also within MinNotifyIntervalS of another mail. Retries cover a
// short glitch; each attempt ends within CheckTimeoutS (the plugin stops
// itself after 8 s). They have no OnlyIfNotExists, DependsOn or RunInterval,
// so the f3s mute cannot hide them, and they are not Local: the state lives
// on the host, so whichever frontend is the checker reads the same thing.
// The checks are separate so a failing Health cannot hide a new alert.
func addStatusFileChecks(checks map[string]gogiosCheck) {
	for _, name := range statusFileHosts {
		address := wireGuardIPv4(name)
		url := fmt.Sprintf("http://%s:8008/status.json", address)
		for _, mode := range []struct{ title, arg string }{{"Health", "health"}, {"Alerts", "alerts"}} {
			checks["Check Status "+mode.title+" "+name] = gogiosCheck{
				Plugin:        statusFilePlugin,
				Args:          List("--url", url, "--host", name, "--mode", mode.arg),
				Retries:       2,
				RetryInterval: 5,
				Immediate:     true,
			}
		}
	}
}

// wireGuardIPv4 returns name's wg0 IPv4 address from the mesh inventory and
// panics for an unknown name, a programming error caught by any plan.
func wireGuardIPv4(name string) string {
	for _, peer := range WireGuardAddresses() {
		if peer.Name == name {
			return peer.IPv4
		}
	}
	panic(fmt.Sprintf("frontends: %s is not a WireGuard peer", name))
}

// addMotionEyeChecks checks motionEye on pi2 (gonf motioneye) directly over
// wg0, port 8765, which firewalld on pi2 admits from the frontends only.
// /version/ needs no login and lists motion's version, so the string proves
// motionEye itself answered. pi2 stays up while f3s is taken down, so, like
// the status-file checks, it is not muted by f3s_taken_down and does not
// depend on the (muted) wg0 ping.
func addMotionEyeChecks(checks map[string]gogiosCheck) {
	checks["Check motionEye pi2.wg0.wan.buetow.org"] = gogiosCheck{
		Plugin:        gogiosPluginDir + "/check_http",
		Args:          List("-H", wireGuardIPv4("pi2"), "-p", "8765", "-u", "/version/", "-s", "motion_version", "-4"),
		RandomSpread:  10,
		Retries:       2,
		RetryInterval: 10,
	}
}
