#!/bin/sh
# SMART state of the internal disks (adaN) for node_exporter's textfile
# collector; root cron, hourly. Installed by gonf (freebsd_monitoring_smart).
# USB disks (daN) are skipped: the key sticks have no SMART.
#
# Only attributes that count defects or transfer errors are exported. The
# raw value is what matters; vendors scale the normalized one as they like.
set -u
PATH=/bin:/usr/bin:/sbin:/usr/sbin:/usr/local/sbin
export PATH
umask 022
TEXTFILE_DIR=${SMART_TEXTFILE_DIR:-/var/tmp/node_exporter}
OUT=smart.prom

# disk_metrics DISK: smartctl's exit status is a bit mask in which only bits
# 0 and 1 mean "could not read the disk"; bit 3 is a failed health check.
disk_metrics() {
    out=$(smartctl -H -A "/dev/$1"); rc=$?
    if [ $((rc & 3)) -ne 0 ]; then
        printf 'node_smart_read_success{disk="%s"} 0\n' "$1"
        return
    fi
    printf 'node_smart_read_success{disk="%s"} 1\n' "$1"
    printf '%s\n' "$out" | awk -v disk="$1" '
        /^SMART overall-health/ { printf "node_smart_healthy{disk=\"%s\"} %d\n", disk, /PASSED/ }
        $1 ~ /^(5|187|197|198|199)$/ && $10 ~ /^[0-9]+/ {
            printf "node_smart_attribute_raw{disk=\"%s\",id=\"%s\",name=\"%s\"} %d\n", disk, $1, $2, $10
        }'
}

# The textfile directory belongs to nobody, so nothing is written or chmodded
# in it: only the finished file is renamed into it, from a root-private
# directory on the same filesystem (see zfs_pool_metrics.sh, task cf5).
work=$(mktemp -d /var/tmp/smart-metrics.XXXXXXXX) || exit 1
trap 'rm -rf "$work"' EXIT
{
    echo '# HELP node_smart_read_success Whether smartctl could read the disk.'
    echo '# TYPE node_smart_read_success gauge'
    echo '# HELP node_smart_healthy The disk'"'"'s own overall health assessment.'
    echo '# TYPE node_smart_healthy gauge'
    echo '# HELP node_smart_attribute_raw Raw SMART error counters.'
    echo '# TYPE node_smart_attribute_raw gauge'
    for disk in $(sysctl -n kern.disks); do
        case $disk in ada*) disk_metrics "$disk" ;; esac
    done
} > "$work/$OUT" || exit 1
chmod 644 "$work/$OUT" || exit 1
cd -P "$TEXTFILE_DIR" && [ "$(pwd -P)" = "$TEXTFILE_DIR" ] && mv -f "$work/$OUT" .
