package freebsd

import . "git.buetow.org/gonf/api"

// GuestHosts adopts only the standalone guest's host database, not its baseline.
type GuestHosts struct{ RequiresRoot }

// Config manages the fleet block of /etc/hosts; this guest's own rows stay.
func (GuestHosts) Config() { Base{}.Hosts() }
