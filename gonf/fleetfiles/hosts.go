// Package fleetfiles owns the fleet's rows in every host's /etc/hosts.
package fleetfiles

import . "git.buetow.org/gonf/api"

// retired is the shell merger that kept the block before gonf had WithBlock:
// the script, its input and the helper that ran it. Remove the list once every
// host had a push after 2026-12-24.
var retired = List("/usr/local/sbin/gonf-fleet-hosts", "/usr/local/etc/gonf-fleet-hosts",
	"/usr/local/sbin/gonf-endpoint-migration")

// EtcHosts keeps rows in the block "fleet" of /etc/hosts. Everything outside its
// markers belongs to the host and stays as it is. A row there that names a
// fleet host as well wins if it comes first, so remove such a row by hand when
// a new host joins.
func EtcHosts(rows []string) {
	File("/etc/hosts", WithBlock("fleet", rows...), RootOwned)
	NoFile(retired)
}
