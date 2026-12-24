package netbsd

import (
	"git.buetow.org/conf/gonf/etchosts"
	"git.buetow.org/conf/gonf/fleetfiles"
	. "git.buetow.org/gonf/api"
)

// HostFile owns the fleet portion of the NetBSD controllers' host databases.
type HostFile struct{ RequiresRoot }

// Config manages the fleet block of /etc/hosts; other rows stay.
func (HostFile) Config() {
	fleetfiles.EtcHosts(etchosts.LabHostsBlock())
}
