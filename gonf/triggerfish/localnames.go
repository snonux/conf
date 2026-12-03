package triggerfish

import (
	. "github.com/snonux/gonf/api"

	"github.com/snonux/conf/gonf/etchosts"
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

// unboundFragmentCheck validates a candidate fragment together with the
// live unbound.conf: it copies the live file without its include lines,
// includes only the candidate and runs unbound-checkconf on the copy. A
// failed check keeps the old fragment, so a later unbound start (rc_pre runs
// unbound-checkconf) or reboot cannot fail on it.
const unboundFragmentCheck = `d=$(mktemp -d); trap 'rm -rf "$d"' EXIT
grep -v '^include:' ` + unboundConf + ` > "$d/unbound.conf"
cp "$1" "$d/fragment.conf"
echo "include: \"$d/fragment.conf\"" >> "$d/unbound.conf"
unbound-checkconf "$d/unbound.conf" >/dev/null`

// unboundRestartIfIncluded restarts unbound only when the live profile
// includes the directory: before that profile is applied the fragment is
// inert. A restart, not a reload: unbound re-reads its configuration on
// SIGHUP as _unbound inside its chroot, and the root-only unbound.conf
// would make that reload fail.
const unboundRestartIfIncluded = `grep -qxF 'include: "` + unboundLocalGlob + `"' ` + unboundConf + ` || exit 0
rcctl restart unbound`

// LocalNames installs unbound's fragment of the lab view's names, forward and reverse.
//
// The records are etchosts.UnboundLocalData: every lab-view name that agrees
// with the public zone, plus the aux hosts' extra names, whose values are
// gonf secrets and never reach the public zone. Lab and Wi-Fi clients of
// this unbound then get a PTR answer for every fleet address. The fragment
// is validated with the live configuration before it is installed; unbound
// restarts on a change only once the live profile includes the directory
// (see unboundRestartIfIncluded).
func (Base) LocalNames() {
	EnsureDir(unboundLocalDir, RootPrivate)
	fragment := File(unboundLocalDir+"/names.conf", WithContent(etchosts.UnboundLocalData()), RootPrivate,
		WithValidation("sh", List("-ec", unboundFragmentCheck, "unbound-fragment-check", CandidatePath)))
	Command("sh", List("-ec", unboundRestartIfIncluded), WithName("unbound-restart-local-names"), OnChange(fragment))
}
