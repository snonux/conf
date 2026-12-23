#!/bin/sh
# Negotiated speed of the LAN port for node_exporter's textfile collector;
# root cron, every minute. Installed by gonf (freebsd_monitoring_link).
#
# FreeBSD's node_exporter has no link speed. On 2026-12-23 f0 lost its link
# for about 15 s, which cost etcd its leader, and came back at 100 Mbit/s
# instead of 1000 without anything noticing (task 3f5).
set -u
PATH=/bin:/usr/bin:/sbin:/usr/sbin
export PATH
umask 022
TEXTFILE_DIR=${LINK_TEXTFILE_DIR:-/var/tmp/node_exporter}
OUT=link.prom
IF=re0

# link_mbits reads ifconfig's output: "(1000baseT <full-duplex>)" is 1000,
# "2500Base-T" 2500, and a port without a link is 0.
link_mbits() {
    awk '/^[ \t]*media:/ { if (match($0, /\([0-9]+[Bb]ase/)) speed = substr($0, RSTART + 1) + 0 }
         /^[ \t]*status: active/ { up = 1 }
         END { print up ? speed + 0 : 0 }'
}

# Written elsewhere and renamed in, as in smart_metrics.sh: the textfile
# directory belongs to nobody.
work=$(mktemp -d /var/tmp/link-metrics.XXXXXXXX) || exit 1
trap 'rm -rf "$work"' EXIT
mbits=$(ifconfig "$IF" | link_mbits) || exit 1
{
    echo '# HELP node_link_speed_mbits Negotiated speed of the port, 0 without a link.'
    echo '# TYPE node_link_speed_mbits gauge'
    printf 'node_link_speed_mbits{device="%s"} %s\n' "$IF" "$mbits"
} > "$work/$OUT" || exit 1
chmod 644 "$work/$OUT" || exit 1
cd -P "$TEXTFILE_DIR" && [ "$(pwd -P)" = "$TEXTFILE_DIR" ] && mv -f "$work/$OUT" .
