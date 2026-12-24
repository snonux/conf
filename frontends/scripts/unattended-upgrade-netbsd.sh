#!/bin/ksh
#
# unattended-upgrade-netbsd — unattended package updates for NetBSD pi0/pi1.
#
#   pkgs    pkgin upgrade + signed fleet packages (probe-gated), restart daemons
#   reboot  reboot if the on-disk /netbsd kernel differs from the booted one
#
# Phase 1: no base-system updates (sysupdate not in pkgin; see plan §3).
# Cron-driven with jitter. Logs to /var/log/unattended-upgrade.log (no MTA
# on the Pis — journal/log observation only). Companion plan:
# frontends/docs/unattended-upgrades.md; "plan §N" below refers to
# docs/archive/frontends/docs/unattended-upgrades-pi.plan.md
#
# Every mode is gated on the partner Pi serving the static site marker over
# HTTP. Patching or rebooting the only healthy static-site host would take
# f3s.buetow.org / snonux.foo down behind relayd.

# Non-interactive NetBSD root shells lack pkgsrc and /sbin — pkgin, sysctl,
# and reboot would otherwise be "not found".
PATH=/usr/bin:/bin:/usr/sbin:/sbin:/usr/pkg/bin:/usr/pkg/sbin:/usr/local/bin:/usr/local/sbin
export PATH

umask 077

LOG=/var/log/unattended-upgrade.log
SERVICES=/etc/unattended-upgrade-services
LOCK=/var/run/unattended-upgrade.lock

# Our own packages, and the pkg_install.conf that accepts only those signed by
# us (gonf netbsd.PkgRepo). It is passed per call instead of being the system
# default, because the official pkgsrc packages pkgin installs are unsigned.
readonly FLEET_PKGS='dtail f3sctl'
readonly FLEET_CONF=/etc/f3s-pkgrepo/pkg_install.conf

readonly LOOKUP_TIMEOUT=10
readonly HEALTH_TRIES=3
readonly HEALTH_RETRY_SLEEP=2
# Static-site marker (verified live 2026-09-16). bozohttpd -X means a
# non-empty body alone could be a directory listing of a broken docroot.
readonly PARTNER_MARKER='Hello, it works'

mode=${1:-}
case $mode in
pkgs|reboot) ;;
*) print -u2 "usage: $0 pkgs|reboot"; exit 64 ;;
esac

log() {
	printf '[%s] %s\n' "$(date '+%Y-%m-%dT%H:%M:%S')" "$*" | tee -a "$LOG"
}

# Jitter only for cron runs (no tty); manual runs are instant.
[ -t 0 ] || sleep $((RANDOM % 1200))

case $(hostname -s) in
pi0) PARTNER=pi1.lan.buetow.org ;;
pi1) PARTNER=pi0.lan.buetow.org ;;
*) PARTNER= ;;
esac

# Partner must serve the static-site marker over HTTP on port 80. DNS for
# *.lan.buetow.org comes from /etc/hosts on these Pis (wg0 names do not
# resolve here). Failures are retried HEALTH_TRIES times.
partner_up() {
	[ -n "$PARTNER" ] || return 1
	local -i attempt=1
	local -i ok=0
	while [ $attempt -le $HEALTH_TRIES ]; do
		if timeout $LOOKUP_TIMEOUT ftp -o - \
			"http://$PARTNER/" 2>/dev/null \
			| grep -q "$PARTNER_MARKER"; then
			ok=1
			break
		fi
		attempt=$((attempt + 1))
		[ $attempt -le $HEALTH_TRIES ] && sleep $HEALTH_RETRY_SLEEP
	done
	[ $ok -eq 1 ]
}

# Custom fleet pkgrepo is k3s-backed; relayd serves an HTTP-200
# "Server turned off" page when the backend sleeps. Require a non-empty
# listing without that marker and with .tgz entries.
pkgrepo_up() {
	local body
	local ver arch
	ver=$(uname -r)
	arch=$(uname -p)
	body=$(timeout $LOOKUP_TIMEOUT ftp -o - \
		"https://pkgrepo.f3s.buetow.org/netbsd/${ver}/packages/${arch}/" \
		2>/dev/null) || return 1
	[ -n "$body" ] || return 1
	printf '%s' "$body" | grep -q "Server turned off" && return 1
	printf '%s' "$body" | grep -q "\.tgz"
}

# Whole-job lock. Steal locks older than 2 h (crash / power loss).
# Log to $LOG (no MTA on the Pis — syslog-only skips are easy to miss).
if ! mkdir "$LOCK" 2>/dev/null; then
	if [ -n "$(find "$LOCK" -mmin +120 2>/dev/null)" ]; then
		rmdir "$LOCK" && mkdir "$LOCK" 2>/dev/null \
			|| { log "stale lock unreadable, skipping $mode"; exit 0; }
	else
		log "skipped $mode, another run holds the lock"
		exit 0
	fi
fi
trap 'rmdir "$LOCK" 2>/dev/null' EXIT

if ! partner_up; then
	if [ -n "$PARTNER" ]; then
		log "skipped $mode: partner $PARTNER not operational"
	else
		log "skipped $mode: no partner configured for $(hostname)"
	fi
	exit 0
fi

# Compare the on-disk kernel (what /netbsd) with the booted version
# (sysctl kern.version line 1). Do NOT use /var/run/dmesg.boot line 1 —
# on NetBSD that is the copyright line. Trim whitespace; fail-safe = no
# reboot when either side is empty.
kernel_reboot_pending() {
	local ondisk booted
	ondisk=$(what /netbsd 2>/dev/null | grep -m1 NetBSD \
		| sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
	booted=$(sysctl -n kern.version 2>/dev/null | sed -n '1p' \
		| sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
	[ -n "$ondisk" ] && [ -n "$booted" ] && [ "$ondisk" != "$booted" ]
}

restart_services() {
	[ -f "$SERVICES" ] || return 0
	while IFS= read -r svc; do
		[ -n "$svc" ] || continue
		case $svc in \#*) continue ;; esac
		if [ -x "/etc/rc.d/$svc" ]; then
			if /etc/rc.d/"$svc" status >/dev/null 2>&1; then
				log "restarting $svc"
				/etc/rc.d/"$svc" restart >/dev/null 2>&1 \
					|| log "WARNING: /etc/rc.d/$svc restart failed"
			else
				log "not running: $svc — skipped"
			fi
		else
			log "no rc.d script: $svc — skipped"
		fi
	done <"$SERVICES"
}

# Prints the directory of our own packages for this release and architecture.
fleet_url() {
	print "https://pkgrepo.f3s.buetow.org/netbsd/$(uname -r)/packages/$(uname -p)/"
}

# Downloads package $1 (name-version) from URL $2 into $FLEET_TMP and accepts
# it only if our certificate signed all of it and it holds the package its
# file name claims. pkg_add checks signatures too, but only while unpacking:
# a damaged or tampered package fails there after the old version is gone.
fetch_fleet_pkg() {
	local name=$1 url=$2 file="$FLEET_TMP/$1.tgz" real
	ftp -V -o "$file" "$url" || { print "download failed"; return 1; }
	# pkg_admin says nothing about a package without any signature.
	pkg_admin -C "$FLEET_CONF" check-signature "$file" \
		|| { print "no valid signature of ours"; return 1; }
	real=$(pkg_info -X "$file" 2>/dev/null | sed -n 's/^PKGNAME=//p')
	[ "$real" = "$name" ] || { print "$file contains '$real'"; return 1; }
}

# Installs the newest repo version of package stem $1 unless that version, or
# a newer one, is installed already: an old signed package must not come back.
upgrade_fleet_pkg() {
	local stem=$1 installed url name out
	installed=$(pkg_info -e "$stem")
	url=$(PKG_PATH=$(fleet_url) pkg_admin findbest "$stem-[0-9]*") \
		|| { log "$stem not found in $(fleet_url)"; return 1; }
	name=${url##*/}
	name=${name%.tgz}
	[ "$name" = "$installed" ] && return 0
	if [ -n "$installed" ] \
		&& ! pkg_admin pmatch "$stem>${installed#"$stem"-}" "$name"; then
		log "keeping $installed, the repo only has $name"
		return 0
	fi
	if ! out=$(fetch_fleet_pkg "$name" "$url" 2>&1); then
		log "$name REFUSED, keeping ${installed:-nothing}: $out"
		return 1
	fi
	custom_changed=1
	if ! out=$(pkg_add -C "$FLEET_CONF" -u "$FLEET_TMP/$name.tgz" 2>&1); then
		log "pkg_add $name FAILED — investigate: $out"
		return 1
	fi
	log "installed $name (was ${installed:-absent}): $out"
}

# Updates every fleet package; one failing does not hold back the others.
upgrade_fleet_pkgs() {
	local stem
	FLEET_TMP=$(mktemp -d /var/tmp/unattended-upgrade.XXXXXX) \
		|| { custom_failed=1; return; }
	for stem in $FLEET_PKGS; do
		upgrade_fleet_pkg "$stem" || custom_failed=1
		rm -f "$FLEET_TMP"/*.tgz
	done
	rmdir "$FLEET_TMP"
}

case $mode in

pkgs)
	for mp in / /usr /var; do
		avail=$(df -k "$mp" | awk 'NR==2 {print $4}')
		if [ "${avail:-0}" -lt 262144 ]; then
			log "pkgs aborted: only ${avail}KB free on $mp (need 256MB)"
			exit 1
		fi
	done

	# Official pkgsrc via pkgin (custom fleet repo is NOT in
	# repositories.conf — pkgin never touches dtail/f3sctl).
	# pkgin always prints "calculating dependencies...done." — a non-empty
	# body is NOT a change. Real no-ops end with "nothing to do."
	# Quirk: upgrading pkgin itself prints "Re-run pkgin upgrade" and exits
	# cleanly with keepables still pending — re-run once (same pattern as
	# OpenBSD syspatch self-update).
	pkgin_changed=""
	out=""
	for attempt in 1 2; do
		step=$(pkgin -y upgrade 2>&1)
		rc=$?
		if [ -n "$step" ]; then
			out="${out}${step}
"
		fi
		if [ "$rc" -ne 0 ]; then
			log "pkgin -y upgrade FAILED (rc=$rc) — investigate"
			printf '%s\n' "$out" | tee -a "$LOG"
			exit 1
		fi
		printf '%s\n' "$step" | grep -q 'Re-run.*pkgin upgrade' || break
		[ "$attempt" -eq 1 ] && log "pkgin upgraded its own tool — running again"
	done
	if printf '%s\n' "$out" | grep -q 'nothing to do'; then
		: # clean no-op (may still appear after a tool-only first pass)
		if printf '%s\n' "$out" | grep -q 'upgrading '; then
			pkgin_changed=1
			log "pkgin -y upgrade:"
			printf '%s\n' "$out" | tee -a "$LOG"
		fi
	else
		pkgin_changed=1
		log "pkgin -y upgrade:"
		printf '%s\n' "$out" | tee -a "$LOG"
	fi

	# Our own packages, each signed on the laptop. Skipped with a WARNING
	# when k3s is asleep (not a hard failure).
	custom_changed=""
	custom_failed=""
	if pkgrepo_up; then
		upgrade_fleet_pkgs
	else
		log "WARNING: $(fleet_url) not operational — skipping custom-repo packages this window"
	fi

	# Restart when pkgsrc changed even if custom pkg_add failed — otherwise
	# updated binaries keep running old code until a later clean window.
	if [ -n "$pkgin_changed" ] || [ -n "$custom_changed" ]; then
		restart_services
	fi
	[ -z "$custom_failed" ] || exit 1
	;;

reboot)
	if kernel_reboot_pending; then
		log "rebooting to activate the new kernel"
		sync
		sleep 2
		rmdir "$LOCK" 2>/dev/null
		trap - EXIT
		reboot
	fi
	;;
esac

exit 0
