package rocky

import (
	"git.buetow.org/conf/gonf/etchosts"
	"git.buetow.org/conf/gonf/fleetfiles"
	. "git.buetow.org/gonf/api"
)

// HostFile manages the Pi/standalone fleet block; rnodes.Base owns r-node hosts.
type HostFile struct{ RequiresRoot }

func (HostFile) WhenConfig() TaskOption { return WhenHostnameIn("pi2", "pi3", "rocky") }

// Config manages the fleet block of /etc/hosts; other rows stay.
func (HostFile) Config() {
	fleetfiles.EtcHosts(etchosts.LabHostsBlock())
}
