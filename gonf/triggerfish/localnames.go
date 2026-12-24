package triggerfish

import (
	. "git.buetow.org/gonf/api"

	"git.buetow.org/conf/gonf/etchosts"
)

// unboundLocalDir holds the unbound fragments that are not part of the
// router profiles. The profiles' unbound.conf includes unboundLocalGlob
// (profileDNS); a glob that matches nothing is fine for unbound, so a
// restored older profile or an empty directory still starts. Only
// LocalNames writes here, and router-rollback neither snapshots nor
// restores this directory: a profile trial leaves these names alone.
const (
	unboundLocalDir  = "/var/unbound/etc/local.d"
	unboundLocalGlob = unboundLocalDir + "/*.conf"
	unboundConf      = "/var/unbound/etc/unbound.conf"
)

// LocalNames installs unbound's fragment of the lab view's names, forward and reverse.
//
// The records are etchosts.UnboundLocalData: every lab-view name that agrees
// with the public zone, plus the aux hosts' extra names, whose values are
// gonf secrets and never reach the public zone. Lab and Wi-Fi clients of
// this unbound then get a PTR answer for every fleet address.
//
// A fragment that unbound-checkconf refuses together with the live
// unbound.conf is taken back, so a later unbound start (rc_pre runs
// unbound-checkconf) or reboot cannot fail on it.
//
// unbound restarts only when the live profile includes the directory: before
// that profile is applied the fragment is inert. A restart, not a reload:
// unbound re-reads its configuration on SIGHUP as _unbound inside its chroot,
// and the root-only unbound.conf would make that reload fail.
func (Base) LocalNames() {
	EnsureDir(unboundLocalDir, RootPrivate)
	fragment := File(unboundLocalDir+"/names.conf", WithContent(etchosts.UnboundLocalData()), RootPrivate,
		WithLiveValidation("unbound-checkconf", List(unboundConf)))
	Sh("rcctl restart unbound", WithName("unbound-restart-local-names"), OnChange(fragment),
		OnlyIf("grep", List("-qxF", `include: "`+unboundLocalGlob+`"`, unboundConf)))
}
