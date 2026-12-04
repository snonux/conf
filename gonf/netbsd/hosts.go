package netbsd

import (
	"git.buetow.org/conf/gonf/etchosts"
	"git.buetow.org/conf/gonf/fleetfiles"
	. "git.buetow.org/gonf/api"
)

// HostFile owns the fleet portion of the NetBSD controllers' host databases.
type HostFile struct{ RequiresRoot }

// Config merges accepted fleet names while retaining local and loopback rows.
func (HostFile) Config() {
	data := etchosts.TemplateData()
	fleetfiles.MergeHosts(append(data.LAN, data.WireGuard...))
}
