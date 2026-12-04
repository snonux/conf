#!/bin/ksh
# Exercise how dns-publish.ksh (task j82) makes the running NSD pick up a
# commit, without an OpenBSD host. The script's fixed /var/nsd paths are
# rewritten into a scratch tree; hostname, rcctl, nsd-control, sleep, the NSD
# checkers, install(1) and gonf's dns-zone-* subcommands are faked. The fake
# rcctl keeps NSD's running state in a file and refuses to start NSD while
# the live nsd.conf contains BROKEN (or while FAIL_START is set). nsd-checkzone
# fails with FAIL_CHECKZONE set. Requires a ksh, OpenBSD's or ksh93 (both
# scripts use print; bash cannot run them); the harness itself avoids
# ksh93-only syntax.
#
# Covers: first publication and an nsd.conf change restart NSD; a
# zone-only change reloads it; an unchanged run does nothing; a failed
# install rolls back and restarts; a restart that leaves NSD stopped rolls
# back and starts NSD on the restored set; a rollback that cannot start NSD
# keeps the journal and refuses later publications until NSD starts; a
# stopped NSD is left alone; a finished run releases the publication lock;
# a live publisher's lock makes a Gonf (role-less) run wait and fail, a
# failover (-r) run exit 0, and is never stolen; the Gonf run sleeps one
# second LOCK_WAIT_SECONDS times (3 here) before it fails, while a failover
# run and a run that finds the lock free never sleep; a zone that fails
# nsd-checkzone refuses publication instead of installing the broken zone
# (fb2), and the same change publishes once nsd-checkzone passes; without a
# state file the role follows the weekly preferred role (Standby in even UTC
# weeks), and a former NSD secondary's first serial continues from its
# transferred zone. date(1) is faked for `+%U` so the role does not depend on
# the real calendar week (FAKE_WEEK, default an odd week: the Master role).
# The fake sleep returns at once and logs each call to $sleeps (reset by
# every run_case), so the lock cases can count how long a run waited; the
# copy calls it by path, as ksh93's builtin sleep ignores PATH.

set -eu

script_dir=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/dns-publish-test.XXXXXX")
trap 'rm -rf "$work"' EXIT

fake=$work/bin
root=$work/root
log=$work/actions.log
sleeps=$work/sleeps
state=$work/nsd.state
lock=$root/gonf-publisher/lock
journal=$root/gonf-publisher/journal
mkdir -p "$fake" "$root/etc/gonf-publisher/zones"
print running >"$state"

# ksh93 has a builtin sleep that PATH cannot override, so the copy calls the
# fake by its path; OpenBSD's ksh would find it on PATH either way.
sed \
    -e "s|/var/nsd|$root|g" \
    -e "s|^\\([[:space:]]*\\)sleep |\\1$fake/sleep |" \
    -e "s|/usr/local/bin/gonf|$fake/gonf|" \
    -e "s|^readonly LOCK_WAIT_SECONDS=.*|readonly LOCK_WAIT_SECONDS=3|" \
    "$script_dir/dns-publish.ksh" >"$work/dns-publish.ksh"

cat >"$fake/hostname" <<'EOF'
#!/bin/sh
echo blowfish
EOF

cat >"$fake/date" <<'EOF'
#!/bin/sh
case "$*" in
*%U*) echo "${FAKE_WEEK:-03}" ;;
*) exec /bin/date "$@" ;;
esac
EOF

cat >"$fake/sleep" <<EOF
#!/bin/sh
echo "sleep \$*" >>"$sleeps"
EOF

cat >"$fake/rcctl" <<EOF
#!/bin/sh
start() {
    if [ -n "\${FAIL_START:-}" ] || grep -q BROKEN "$root/etc/nsd.conf" 2>/dev/null; then
        echo stopped >"$state"
        return 1
    fi
    echo running >"$state"
}
case \$1 in
check) [ "\$(cat "$state")" = running ] ;;
start) echo "rcctl \$*" >>"$log"; start ;;
restart) echo "rcctl \$*" >>"$log"; echo stopped >"$state"; start ;;
*) echo "rcctl \$*" >>"$log" ;;
esac
EOF

cat >"$fake/nsd-control" <<EOF
#!/bin/sh
echo "nsd-control \$*" >>"$log"
EOF

printf '#!/bin/sh\nexit 0\n' >"$fake/nsd-checkconf"

# FAIL_CHECKZONE makes nsd-checkzone fail with realistic zonec(8) stderr, so
# a case can confirm validate_candidate actually refuses a broken zone
# instead of silently accepting it (fb2).
cat >"$fake/nsd-checkzone" <<'EOF'
#!/bin/sh
if [ -n "${FAIL_CHECKZONE:-}" ]; then
    echo "zonec[1]: error: $1:2: parse error near '@STANDBY_IPV4@'" >&2
    exit 1
fi
exit 0
EOF

# install -m mode -o owner -g group source destination; ownership is ignored
# because the test does not run as root. FAIL_INSTALL makes the nsd.conf
# install fail, so the commit has to roll back.
cat >"$fake/install" <<'EOF'
#!/bin/sh
while getopts "m:o:g:" option; do :; done
shift $((OPTIND - 1))
case $1 in
*/nsd.conf) [ -z "${FAIL_INSTALL:-}" ] || exit 1 ;;
esac
cp "$1" "$2"
EOF

# Zones carry their serial on a "serial N" line: dns-zone-serial prints it
# and dns-zone-equivalent compares the files without it, as the real
# subcommands ignore the SOA serial.
cat >"$fake/gonf" <<'EOF'
#!/bin/sh
case $1 in
dns-zone-serial) awk '$1 == "serial" { print $2 }' "$3" ;;
dns-zone-equivalent)
    grep -v '^serial ' "$3" >"$3.cmp"
    grep -v '^serial ' "$4" >"$4.cmp"
    cmp -s "$3.cmp" "$4.cmp"; status=$?
    rm -f "$3.cmp" "$4.cmp"
    exit "$status"
    ;;
*) exit 2 ;;
esac
EOF
chmod +x "$fake"/*

inputs=$root/etc/gonf-publisher
cat >"$inputs/publisher.conf" <<'EOF'
DEFAULT_ROLE="fishfinger"
MASTER_NAME="fishfinger"
MASTER_IPV4="192.0.2.1"
MASTER_IPV6="2001:db8::1"
STANDBY_NAME="blowfish"
STANDBY_IPV4="192.0.2.2"
STANDBY_IPV6="2001:db8::2"
PUBLISHER_FQDN="blowfish.example.org"
ZONES="example.org"
REMOVED_ZONES=""
EOF
printf 'server:\n\thide-version: yes\n' >"$inputs/nsd.conf"
printf 'serial @SERIAL@\nwww A @MASTER_IPV4@\n' >"$inputs/zones/example.org.zone.tpl"

failures=0
status=0

# check name command...: record a failure unless the command succeeds.
check() {
    name=$1
    shift
    if "$@"; then
        print "ok   $name"
    else
        print "FAIL $name"
        failures=$((failures + 1))
    fi
}

# run_case name expected-status expected-actions [VAR=value...] [-- args...]:
# run the publisher with the VAR=value assignments exported and args passed
# to it, and compare its exit status and the NSD actions it logged (one per
# line, "" for none). Positional parameters only, so this also parses under
# OpenBSD's ksh (no ksh93 arrays).
run_case() {
    name=$1 want_status=$2 expected=$3
    shift 3
    : >"$log"
    : >"$sleeps"
    if (
        while [ $# -gt 0 ] && [ "$1" != -- ]; do
            export "${1?}"
            shift
        done
        [ $# -eq 0 ] || shift
        PATH="$fake:$PATH" exec ksh "$work/dns-publish.ksh" "$@"
    ) >>"$work/output" 2>&1; then
        status=0
    else
        status=$?
    fi
    actual=$(cat "$log")
    if [ "$actual" = "$expected" ] && [ "$status" -eq "$want_status" ]; then
        print "ok   $name"
    else
        print "FAIL $name: expected $want_status '$expected', got $status '$actual'"
        failures=$((failures + 1))
    fi
}

running() { [ "$(cat "$state")" = running ]; }
# slept count: the last run_case called sleep 1 exactly count times and never
# slept any other duration (awk, as OpenBSD's wc pads its count).
slept() {
    [ "$(awk '$0 == "sleep 1" { n++ } END { print n + 0 }' "$sleeps")" -eq "$1" ] &&
        [ "$(awk 'END { print NR }' "$sleeps")" -eq "$1" ]
}
stopped() { ! running; }

run_case "first publication restarts" 0 "rcctl restart nsd"
run_case "unchanged inputs do nothing" 0 ""
printf 'serial @SERIAL@\nwww A @STANDBY_IPV4@\n' >"$inputs/zones/example.org.zone.tpl"
run_case "zone-only change reloads" 0 "nsd-control reload"
printf '\nzone:\n\tname: "example.org"\n' >>"$inputs/nsd.conf"
run_case "nsd.conf change restarts" 0 "rcctl restart nsd"
cp "$inputs/nsd.conf" "$work/v2-nsd.conf"
print '# v3' >>"$inputs/nsd.conf"
run_case "failed install rolls back with a restart" 1 "rcctl restart nsd" FAIL_INSTALL=1
check "rollback restored the previous nsd.conf" test "$(grep -c '# v3' "$root/etc/nsd.conf")" -eq 0
check "a complete rollback drops its journal" test ! -e "$journal"
cp "$work/v2-nsd.conf" "$inputs/nsd.conf"

# A restart that stops NSD and cannot start it on the new configuration.
cp "$inputs/nsd.conf" "$work/good-nsd.conf"
print '# BROKEN' >>"$inputs/nsd.conf"
run_case "a failed restart rolls back and starts NSD" 1 "rcctl restart nsd
rcctl start nsd"
check "NSD runs on the restored configuration" running
check "the broken configuration is not live" test "$(grep -c BROKEN "$root/etc/nsd.conf")" -eq 0

# The rollback cannot start NSD either: the journal must survive, and later
# runs must refuse to publish until NSD starts again.
run_case "a rollback that cannot start NSD fails" 1 "rcctl restart nsd
rcctl start nsd" FAIL_START=1
check "NSD is still stopped" stopped
check "the incomplete journal is kept" test -f "$journal/incomplete"
run_case "a later run retries the rollback and refuses" 1 "rcctl start nsd" FAIL_START=1
check "the journal is still kept" test -f "$journal/incomplete"
cp "$work/good-nsd.conf" "$inputs/nsd.conf"
run_case "once NSD starts the rollback completes" 0 "rcctl start nsd"
check "NSD runs again" running
check "the recovered journal is gone" test ! -e "$journal"

print stopped >"$state"
print '# v4' >>"$inputs/nsd.conf"
run_case "stopped NSD is left alone" 0 ""
check "stopped NSD stays stopped" stopped
print running >"$state"
run_case "published nsd.conf is now current" 0 ""
check "a finished run releases its lock" test ! -e "$lock"

# A lock owned by a live process (this test's shell) must stop a publication
# that has work to do, and must survive it. The owner's start time comes from
# the publisher's own process_start, not from a copy of its normalization:
# OpenBSD's ps pads `lstart` with trailing blanks, which process_start keeps
# as one trailing space (part of the recorded start on OpenBSD; harmless, as
# every owner comparison in the script goes through process_start). A harness
# that trimmed it (as gt4 found) recorded a different start, and the live lock
# looked stale under OpenBSD's ksh only.
eval "$(sed -n '/^process_start() {$/,/^}$/p' "$script_dir/dns-publish.ksh")"
owner_start=$(process_start $$) || { print -u2 "cannot load process_start from dns-publish.ksh"; exit 1; }
mkdir -m 700 "$lock"
{
    print "pid=$$"
    print "start=$owner_start"
    print "token=0123456789abcdef"
} >"$lock/owner"
printf 'serial @SERIAL@\nwww A @MASTER_IPV4@\n' >"$inputs/zones/example.org.zone.tpl"
run_case "a Gonf run waits for a live lock, then fails" 75 ""
check "it waited LOCK_WAIT_SECONDS (3) one-second sleeps" slept 3
run_case "a failover run skips a live lock" 0 "" -- -r fishfinger
check "the failover run did not wait" slept 0
check "the live publisher's lock is kept" test -f "$lock/owner"
rm -rf "$lock"
run_case "the change is published once the lock is gone" 0 "nsd-control reload"
check "a free lock is taken without waiting" slept 0

# validate_candidate is called as 'validate_candidate || ...', which disables
# ksh's set -e inside the whole function; a nsd-checkzone that fails inside
# its loop must still be caught explicitly rather than being silently
# outvoted by nsd-checkconf's own (unrelated) exit status (fb2).
printf 'serial @SERIAL@\nwww A @STANDBY_IPV4@\n' >"$inputs/zones/example.org.zone.tpl"
run_case "a failing nsd-checkzone refuses publication" 1 "" FAIL_CHECKZONE=1
check "the rejected zone is not installed" grep -q 'A 192.0.2.1' "$root/zones/master/example.org.zone"
check "the rejected journal is not left behind" test ! -e "$journal"
run_case "the same change publishes once nsd-checkzone passes" 0 "nsd-control reload"
check "the previously rejected zone is now installed" grep -q 'A 192.0.2.2' "$root/zones/master/example.org.zone"

# A host without a state file publishes the weekly preferred role: week 44
# is even, so the Standby role (blowfish), which renders @STANDBY_IPV4@ as the
# Master address. A former secondary (no master zone, a transferred copy in
# zones/slave) continues from the transferred serial instead of restarting
# at 1.
rm -f "$root/gonf-publisher/state" "$root/zones/master/example.org.zone"
mkdir -p "$root/zones/slave"
printf 'serial 500\nwww A 192.0.2.9\n' >"$root/zones/slave/example.org.zone"
run_case "a first publication without state reloads" 0 "nsd-control reload" FAKE_WEEK=44
check "it commits the even week's Standby role" grep -qx 'role=blowfish' "$root/gonf-publisher/state"
check "it renders the Standby role's addresses" grep -q 'A 192.0.2.1' "$root/zones/master/example.org.zone"
check "its serial continues from the secondary copy" grep -qx 'serial 501' "$root/zones/master/example.org.zone"
run_case "an odd week does not move a committed role" 0 "" FAKE_WEEK=09
check "the committed role is kept" grep -qx 'role=blowfish' "$root/gonf-publisher/state"

# The publisher's own messages are shown only on failure.
if [ "$failures" -ne 0 ]; then
    cat "$work/output"
    print "$failures failure(s)"
    exit 1
fi
print "all dns-publish cases passed"
