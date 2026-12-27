package netbsd

import (
	"git.buetow.org/conf/gonf/paths"
	. "git.buetow.org/gonf/api"
)

// Controller owns the accepted full inventory overlay, retaining compiled paths.
// Since p34 the overlay also opts f3sctl into the plugs' native HTTPS
// (shelly_https; shelly_http_fallback is off since the router dropped TCP80,
// so a TLS or dial failure is an error, never a plain-HTTP retry) and this
// owner installs the public f3s Shelly CA certificate at f3sctl's default CA
// path. The CA's private key never leaves the controller host.
//
// f3 took f2's place in the k3s cluster on 2026-12-25, when f2 was
// removed due to a hardware defect, so f2 is the standalone host. f3's "guest_autostart" needs f3sctl >= v0.14.0: an older binary ignores
// it and would start f3's unrelated "rocky" VM next to r2, so update the
// package before this overlay.
//
// The overlay's gogios_url reads blowfish's Gogios report over wg0 (task
// or4): the public report pages admit only the home egress addresses, so
// f3sctl's default https://gogios.buetow.org/index.json would depend on the
// Pis' public route. It must match frontends.gogiosWG0URL (plain HTTP on the
// wg0-only httpd listener, port 8080); each frontend's report mirrors the
// checker's, so one frontend is enough, and while blowfish is down f3sctl
// shows no Gogios status.
type Controller struct{ RequiresRoot }

const (
	shellyCADir  = "/usr/local/etc/f3sctl"
	shellyCAFile = shellyCADir + "/shelly-ca.pem"

	liveController      = "/usr/local/etc/f3sctl.json"
	controllerCandidate = liveController + ".gonf-candidate"
	controllerLegacy    = liveController + ".gonf-legacy"
	// controllerHelper adopts and publishes; controllerOwned is the copy it
	// adopted.
	controllerHelper = "/usr/local/sbin/gonf-f3sctl-config"
	controllerOwned  = "/var/db/gonf-endpoint-migration/controller-owned"
)

// Config preserves custom configuration and installs the accepted inventory.
//
// The legacy input and the candidate (f3sctl.json.gonf-{legacy,candidate},
// named .triggerfish-{legacy,candidate} until task f74) are this task's
// staging files: apply publishes the candidate to f3sctl.json, and the
// helper counts a live file equal to either as owned. Their names are
// compiled into the helper (assets/f3sctl-config, exercised offline by
// assets/check-f3sctl-config.py).
//
// The helper refuses a live f3sctl.json that is not an owned file
// (legacy input, current candidate, or the copy adopt recorded). adopt runs
// before a new candidate replaces the old one, so an unedited live file stays
// owned across a candidate update (it replaced the arm lease task a74
// retired). apply records what it published as well, so adopt reruns only
// while the live file differs from that copy (a hand-edited file).
func (Controller) Config() {
	helper := Script(controllerHelper, paths.GonfAsset("netbsd", "f3sctl-config"))
	adopt := Command(controllerHelper, List("adopt"), DependsOn(helper),
		Unless("cmp", List("-s", liveController, controllerOwned)))
	legacy := InstallFile(controllerLegacy, paths.GonfAsset("netbsd", "shelly-endpoints.json"), RootOwned, DependsOn(adopt))
	candidate := InstallFile(controllerCandidate, paths.GonfAsset("netbsd", "controller.json"), RootOwned, DependsOn(adopt))
	// The CA is in place before a configuration that requires it is applied.
	ca := installShellyCA()
	Command(controllerHelper, List("apply"), DependsOn(legacy, candidate, ca),
		Unless("cmp", List("-s", liveController, controllerCandidate)))
}

// installShellyCA installs the public CA certificate that f3sctl pins for the
// plugs' HTTPS (world-readable: the CGI runs as _httpd).
func installShellyCA() Dependency {
	EnsureDir(shellyCADir, RootOwned)
	return InstallFile(shellyCAFile, paths.GonfAsset("netbsd", "shelly-ca.pem"), RootOwned)
}
