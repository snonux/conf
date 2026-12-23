#!/bin/bash
# Offline test of check-nfs-mount.sh: every path is rewritten into a temp
# directory and every command that touches the system (mount, umount, kubectl,
# systemctl, ...) is a stub that records its call. The clock is a file, so a
# 90 second stall takes no time. Usage: check-nfs-mount-test.sh [SCRIPT]
set -u
script=${1:-$(dirname "$0")/../check-nfs-mount.sh}
T=$(mktemp -d) || exit 1
trap 'rm -rf "$T"' EXIT
export T
failures=0

mkdir -p "$T/bin" "$T/mnt"
sed -e "s@/data/nfs/k3svolumes@$T/mnt@g" -e "s@/proc/self/mounts@$T/mounts@g" \
    -e "s@/var/run/@$T/run/@g" -e "s@/run/nfs-mount-monitor@$T/run/nfs-mount-monitor@g" \
    -e "s@/var/lib/@$T/lib/@g" -e "s@/dev/shm/@$T/shm/@g" \
    -e "s@/etc/default/nfs-mount-monitor@$T/default@g" -e "s@/proc/\[0-9\]\*@$T/noproc/*@g" \
    "$script" > "$T/script"

stub() { { echo '#!/bin/bash'; cat; } > "$T/bin/$1"; chmod +x "$T/bin/$1"; }
# date +%s reads the fake clock; other formats are not used by the script.
stub date <<'X'
cat "$T/clock"
X
stub sleep <<'X'
exit 0
X
stub hostname <<'X'
[ "${1:-}" = -s ] && echo r1 || echo r1.lan
X
# Runs the command; a stub that "hangs" returns 124 itself.
stub timeout <<'X'
while [[ "$1" == -* ]]; do [ "$1" = -k ] && shift; shift; done
shift
exec "$@"
X
# stat of the mount point follows $T/read; stat of other files is real,
# except that file ages are taken against the fake clock.
stub stat <<'X'
if [ "${!#}" = "$T/mnt" ]; then
  case $(cat "$T/read") in
  hang) exit 124;;
  stale) echo "stat: cannot statx '$T/mnt': Stale file handle" >&2; exit 1;;
  esac
  exit 0
fi
[ "$1" = -c ] && { cat "$T/clock"; exit 0; }
exit 0
X
# Only the write probes run "sh -c".
stub sh <<'X'
case $(cat "$T/write") in
hang) exit 124;;
rofs) echo "sh: line 1: $T/mnt/x: Read-only file system" >&2; exit 1;;
full) echo "sh: line 1: echo: write error: No space left on device" >&2; exit 1;;
stale) echo "sh: line 1: $T/mnt/x: Stale file handle" >&2; exit 1;;
esac
exit 0
X
stub umount <<'X'
echo "umount $*" >> "$T/calls"; : > "$T/mounts"
X
stub mount <<'X'
echo "mount $*" >> "$T/calls"
[ "$(cat "$T/mount")" = ok ] || exit 32
echo "srv $T/mnt nfs4 rw,hard 0 0" > "$T/mounts"
[ ! -f "$T/after-mount" ] || . "$T/after-mount"
X
stub systemctl <<'X'
echo "systemctl $*" >> "$T/calls"
X
stub kubectl <<'X'
echo "kubectl $*" >> "$T/calls"
[ "$(cat "$T/api")" = up ] || exit 1
case "$1 ${2:-}" in
"get nodes") cat "$T/nodes.json";;
"get "*) echo '{"items":[]}';;
esac
X

# nodes R1 R2: write the node list; each argument is "ready|notready|cordoned"
# for r0 and r2 (r1 is the node under test).
nodes() {
    local name state sep='' out='{"items":['
    for name in r0 r1 r2; do
        case $name in r0) state=$1;; r1) state=ready;; r2) state=$2;; esac
        out+="$sep{\"metadata\":{\"name\":\"$name.lan\"},\"spec\":{\"unschedulable\":$([ "$state" = cordoned ] && echo true || echo false)},\"status\":{\"conditions\":[{\"type\":\"Ready\",\"status\":\"$([ "$state" = notready ] && echo Unknown || echo True)\"}]}}"
        sep=,
    done
    echo "$out]}" > "$T/nodes.json"
}
# reset: a healthy node at time 1000.
reset() {
    rm -rf "${T:?}/run" "${T:?}/lib" "$T/shm" "$T/calls" "$T/default" "$T/after-mount"
    mkdir -p "$T/run" "$T/lib" "$T/shm"; : > "$T/calls"
    echo 1000 > "$T/clock"; echo ok > "$T/read"; echo ok > "$T/write"
    echo ok > "$T/mount"; echo up > "$T/api"; nodes ready ready
    echo "srv $T/mnt nfs4 rw,hard 0 0" > "$T/mounts"
}
# run N: N timer runs, 10 seconds apart.
run() {
    local i
    for ((i = 0; i < $1; i++)); do
        PATH="$T/bin:$PATH" bash "$T/script" >> "$T/log" 2>&1
        echo $(( $(cat "$T/clock") + 10 )) > "$T/clock"
    done
}
called() { grep -q -- "$1" "$T/calls"; }
check() { # check DESCRIPTION COMMAND...
    local what=$1; shift
    if "$@"; then echo "ok   $what"; else echo "FAIL $what"; failures=$((failures + 1)); fi
}
not() { ! "$@"; }
metric() { grep -q "^$1" "$T/lib/node_exporter/textfile_collector/nfs_mount_monitor.prom"; }

reset; echo hang > "$T/read"; run 3
check "a 30s read stall is ridden out" not called umount
echo ok > "$T/read"; run 1; echo hang > "$T/read"; run 8
check "a clean run ends the streak" not called umount
run 3
check "a continuous stall of over 90s is repaired" called umount

reset; echo hang > "$T/write"; run 8
check "an 80s write stall is ridden out" not called umount
echo 'echo ok > "$T/write"' > "$T/after-mount"; run 3
check "a longer write stall is repaired" called umount

reset; echo stale > "$T/read"; run 1
check "one stale handle error waits for the next run" not called umount
run 1
check "a repeated stale handle error is repaired" called umount

reset; : > "$T/mounts"; run 1
check "a missing mount is mounted at once" called "^mount"

reset; echo rofs > "$T/write"; run 15
check "a read-only export is not unmounted" not called umount
check "a read-only export reboots nothing" not called "systemctl reboot"
check "a read-only export is exported as a metric" metric 'nfs_mount_monitor_degraded{host="r1",reason="readonly"} 1'
echo ok > "$T/write"; run 1
check "the read-only metric clears" metric 'nfs_mount_monitor_degraded{host="r1",reason="readonly"} 0'
reset; echo full > "$T/write"; run 15
check "a full export is not unmounted" not called umount

reset; : > "$T/mounts"; echo rofs > "$T/write"; run 7
check "mounting a read-only export counts as repaired" not called "systemctl reboot"

reset; : > "$T/mounts"; echo fail > "$T/mount"; run 6
check "failed repairs with healthy peers cordon the node" called "kubectl cordon r1.lan"
check "failed repairs with healthy peers reboot the node" called "systemctl reboot"
: > "$T/calls"; run 12
check "a second reboot in the same outage is held" not called "systemctl reboot"
echo ok > "$T/mount"; run 2
check "a healthy mount after the reboot uncordons the node" called "kubectl uncordon r1.lan"
: > "$T/calls"; run 1
check "the node is uncordoned only once" not called uncordon

for peer in "cordoned ready" "ready notready"; do
    # shellcheck disable=SC2086
    reset; nodes $peer; : > "$T/mounts"; echo fail > "$T/mount"; run 8
    check "no reboot while a peer is not healthy ($peer)" not called "systemctl reboot"
    check "repairs go on while the reboot is held ($peer)" test "$(grep -c '^mount' "$T/calls")" -ge 7
done
reset; echo down > "$T/api"; : > "$T/mounts"; echo fail > "$T/mount"; run 8
check "no reboot without a reachable API server" not called "systemctl reboot"

[ "$failures" -eq 0 ] && echo "all passed" || { echo "$failures failed"; exit 1; }
