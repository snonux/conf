#!/usr/bin/env ksh93
# Offline test of the reboot path of unattended-upgrade-freebsd.sh: paths are
# rewritten into a temp directory, every system command is a stub, "reboot"
# only records its call, and the delays are zeroed in the copy (sleep is a
# ksh93 builtin, so a stub would not be used). Usage: unattended-upgrade-freebsd.ksh [SCRIPT]
script=${1:-$(dirname "$0")/../unattended-upgrade-freebsd.sh}
work=$(mktemp -d "${TMPDIR:-/tmp}/unattended-freebsd-test.XXXXXX") || exit 1
trap 'rm -rf "$work"' EXIT
export work
typeset -i failures=0
mkdir -p "$work/bin"
sed -e "s@^PATH=.*@PATH=$work/bin:/usr/bin:/bin@" -e "s@/var/@$work/var/@g" \
	-e "s@/etc/unattended@$work/etc/unattended@g" \
	-e "s@^\(readonly [A-Z_]*_SLEEP\)=.*@\1=0@" "$script" >"$work/script"

stub() { { print '#!/bin/sh'; cat; } >"$work/bin/$1"; chmod +x "$work/bin/$1"; }
stub hostname <<'X'
cat "$work/host"
X
stub pkg <<'X'
case $1 in
config) echo FreeBSD:15:amd64;;
upgrade) echo "pkg $*" >>"$work/calls";;
*) exit 1;;
esac
X
stub sync <<'X'
exit 0
X
stub timeout <<'X'
shift; exec "$@"
X
stub freebsd-version <<'X'
[ "$1" = -k ] && cat "$work/installed" || echo 15.1-RELEASE-p2
X
# Weekday slot of f0: %u % 3 == 2, so Tuesday.
stub date <<'X'
case $1 in +%u) echo 2;; +%F) echo 2026-12-22;; *) echo now;; esac
X
stub ping <<'X'
exit 0
X
# The r-node API answers 401 to an anonymous request; "down" prints 000.
stub curl <<'X'
case "$*" in *:6443*) cat "$work/api";; */freebsd/*) echo meta.conf;; *) exit 1;; esac
X
stub vm <<'X'
echo "vm $*" >>"$work/calls"
case $1 in
list) echo "NAME STATE"; for g in fedora rocky; do echo "$g $([ -f "$work/on/$g" ] && echo 'Running (1)' || echo Stopped)"; done;;
stopall) [ -f "$work/stuck" ] && rm -f "$work/on/fedora" || rm -f "$work/on/"*;;
start) [ -f "$work/start-fails" ] && { rm "$work/start-fails"; exit 1; }; touch "$work/on/$2";;
esac
X
stub reboot <<'X'
echo reboot >>"$work/calls"
X

reset() {
	rm -rf "$work/var" "$work/on" "$work/stuck" "$work/start-fails"
	mkdir -p "$work/var/log" "$work/var/run" "$work/var/lib/unattended-upgrade" "$work/on"
	print f0 >"$work/host"
	print 2026-12-22 >"$work/var/lib/unattended-upgrade/last-daily" # no pkg run
	: >"$work/calls"; print 15.1-RELEASE-p3 >"$work/installed"; print 401 >"$work/api"
	touch "$work/on/rocky"
}
run() { ksh93 "$work/script" "$1" >>"$work/out" 2>&1; }
called() { grep -qx -- "$1" "$work/calls"; }
check() {
	typeset what=$1; shift
	if "$@"; then print "ok   $what"; else print "FAIL $what"; failures+=1; fi
}
not() { ! "$@"; }
marker=$work/var/lib/unattended-upgrade/restart-guests

reset; run daily
check "a pending kernel reboots the host" called reboot
: >"$work/calls"; print 15.1-RELEASE-p2 >"$work/installed"; run resume
check "the guest that ran before is started after the boot" called "vm start rocky"
check "a guest that was off stays off" not called "vm start fedora"
: >"$work/calls"; rm -f "$work/on/rocky"; run resume; run daily
check "a guest stopped later is not started again" not called "vm start rocky"

reset; run daily; print 15.1-RELEASE-p2 >"$work/installed"; : >"$work/calls"; touch "$work/start-fails"; run resume
check "a failed first start is retried" test -f "$work/on/rocky"
reset; run daily; print 15.1-RELEASE-p2 >"$work/installed"; : >"$work/calls"; run daily
check "the hourly run resumes too" called "vm start rocky"
reset; print rocky >"$marker"; touch -d '3 hours ago' "$marker"; rm -f "$work/on/rocky"; print 15.1-RELEASE-p2 >"$work/installed"; run resume
check "an old marker is ignored" not called "vm start rocky"

reset; print 000 >"$work/api"; run daily
check "no reboot while another r-node is down" not called reboot
check "the guest is not stopped for a deferred reboot" not called "vm stopall"
rm -f "$work/on/rocky"; run daily
check "without a running k3s guest the r-nodes do not matter" called reboot

reset; touch "$work/on/fedora" "$work/stuck"; run daily
check "a guest that will not stop prevents the reboot" not called reboot
check "guests already stopped are started again" called "vm start fedora"
check "a refused reboot leaves no marker" not test -e "$marker"

reset; print f3 >"$work/host"; rm "$work/var/lib/unattended-upgrade/last-daily"
check "f3 daily succeeds" run daily
check "f3 upgrades packages including the custom repo" called "pkg upgrade -y"
check "f3 never reboots for a pending kernel" not called reboot
: >"$work/calls"; run daily
check "f3 does not upgrade twice in one day" not called "pkg upgrade -y"

((failures == 0)) && print "all passed" || { print "$failures failed"; exit 1; }
