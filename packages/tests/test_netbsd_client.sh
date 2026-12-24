#!/bin/bash
# Test the signed-package part of unattended-upgrade-netbsd on a NetBSD host.
#
#   test_netbsd_client.sh [user@host]     (default paul@pi1.lan.buetow.org)
#
# Runs as an ordinary user with throwaway keys, packages, package database and
# a web server on localhost; nothing installed on the host is touched. The
# functions under test are cut out of the real script, only their settings and
# the package database differ. Packages are built there and signed here by
# sign-netbsd-package.py, so this also proves NetBSD accepts its format.
set -euo pipefail

HOST=${1:-paul@pi1.lan.buetow.org}
CONF=$(cd "$(dirname "$0")/../.." && pwd)
SIGNER=$CONF/packages/scripts/sign-netbsd-package.py
WORK=$(mktemp -d)
REMOTE=$(ssh -p 22 "$HOST" 'mktemp -d /tmp/nbclient.XXXXXX')
[[ $REMOTE == /tmp/nbclient.* ]] || exit 1
trap 'rm -r "$WORK"; ssh -p 22 "$HOST" "rm -r $REMOTE"' EXIT

# Unsigned packages nbtest 1.0, 1.1, 1.2; the file holds the version.
build_packages() {
	ssh -p 22 "$HOST" "sh -es $REMOTE" <<'EOF'
PATH=/usr/sbin:$PATH; cd "$1"; mkdir build prefix db tmp; cd build
printf '@owner root\n@group wheel\nshare/nbtest\n' >plist; echo c >comment; echo d >desc
printf 'MACHINE_ARCH=%s\nOPSYS=NetBSD\nOS_VERSION=%s\nPKGTOOLS_VERSION=%s\n' \
	"$(uname -p)" "$(uname -r)" "$(pkg_info -V)" >info
for v in 1.0 1.1 1.2; do
	mkdir -p stage/share; chmod -R u+w stage; echo $v >stage/share/nbtest
	# Several signature blocks, so tampering shows only after unpacking starts.
	dd if=/dev/urandom bs=1k count=200 2>/dev/null | openssl base64 >>stage/share/nbtest
	pkg_create -B info -c comment -d desc -f plist -I "$1/prefix" -p stage "$PWD/nbtest-$v.tgz"
	cp stage/share/nbtest "nbtest-$v.payload"
done
EOF
	scp -q -P 22 "$HOST:$REMOTE/build/nbtest-*" "$WORK/"
}

# The real signer accepts only the prefix "/"; the test packages must stay in
# the private directory, so allow that one prefix here.
sign() {
	python3 - "$SIGNER" "$REMOTE/prefix" "$@" <<'EOF'
import runpy, sys
script, prefix = sys.argv[1:3]
sys.argv = [script, *sys.argv[3:]]
signer = runpy.run_path(script)
signer["DIRECTIVES"].add("@cwd " + prefix)
signer["main"]()
EOF
}

# One repository directory per case below.
sign_packages() {
	local key v
	cd "$WORK"
	for key in good other; do
		openssl req -x509 -newkey rsa:2048 -nodes -days 2 -keyout $key.key -out $key.pem \
			-subj "/CN=$key" -addext keyUsage=critical,digitalSignature \
			-addext extendedKeyUsage=codeSigning,emailProtection 2>/dev/null
	done
	mkdir -p www/{v10,v11,unsigned,otherkey,tampered,renamed,empty}
	for v in 1.0 1.1; do
		sign --key good.key --cert good.pem --expect "share/nbtest=nbtest-$v.payload" \
			"nbtest-$v.tgz" "www/v${v/./}/nbtest-$v.tgz" >/dev/null
	done
	cp nbtest-1.2.tgz www/unsigned/
	sign --key other.key --cert other.pem --expect share/nbtest=nbtest-1.2.payload \
		nbtest-1.2.tgz www/otherkey/nbtest-1.2.tgz >/dev/null
	cp www/v11/nbtest-1.1.tgz www/tampered/
	printf XXXXXXXX | dd of=www/tampered/nbtest-1.1.tgz bs=1 seek=150000 conv=notrunc status=none
	cp www/v10/nbtest-1.0.tgz www/renamed/nbtest-1.3.tgz
	scp -q -r -P 22 www good.pem "$HOST:$REMOTE/"
	sed -n '/^# Prints the directory of our own packages/,/^case \$mode in/p' \
		"$CONF/frontends/scripts/unattended-upgrade-netbsd.sh" | sed '$d' >functions
	grep -q '^upgrade_fleet_pkgs()' functions
	scp -q -P 22 functions "$HOST:$REMOTE/"
}

run_cases() {
	ssh -p 22 "$HOST" "ksh -s $REMOTE" <<'EOF'
PATH=/usr/bin:/bin:/usr/sbin:/sbin; W=$1; cd "$W"; PORT=18097; failures=0
printf 'VERIFIED_INSTALLATION=always\nCERTIFICATE_ANCHOR_PKGS=%s/good.pem\n' "$W" >pkg.conf
/usr/libexec/httpd -X -b -s -f -I $PORT -i 127.0.0.1 "$W/www" >/dev/null 2>&1 & httpd=$!
sleep 1
. ./functions
FLEET_CONF=$W/pkg.conf FLEET_PKGS=nbtest repo=
log() { print "$*" >>"$W/log"; }
fleet_url() { print "http://127.0.0.1:$PORT/$repo/"; }
pkg_info() { command pkg_info -K "$W/db" "$@"; }
pkg_add() { command pkg_add -K "$W/db" -U "$@"; }
# expect LABEL REPO WANTED-VERSION WANTED-FAILED WANTED-CHANGED
expect() {
	repo=$2 custom_failed= custom_changed=; : >log
	upgrade_fleet_pkgs >out 2>&1
	got="$(pkg_info -e nbtest)/$(head -1 prefix/share/nbtest 2>/dev/null)/$custom_failed/$custom_changed"
	if [ "$got" = "${3:+nbtest-$3}/$3/$4/$5" ]; then print "ok   $1"
	else print "FAIL $1: $got"; cat log out; failures=$((failures + 1)); fi
}
expect "unsigned first install refused"  unsigned ''  1 ''
grep -q "no valid signature of ours" log || { print "FAIL no reason logged"; failures=1; }
expect "signed first install"            v10      1.0 '' 1
expect "same version does nothing"       v10      1.0 '' ''
expect "unsigned upgrade refused"        unsigned 1.0 1  ''
expect "other key refused"               otherkey 1.0 1  ''
expect "tampered refused, old one kept"  tampered 1.0 1  ''
expect "renamed old package refused"     renamed  1.0 1  ''
expect "missing package reported"        empty    1.0 1  ''
expect "signed upgrade"                  v11      1.1 '' 1
expect "no downgrade"                    v10      1.1 '' ''
kill $httpd
ls -d /var/tmp/unattended-upgrade.* 2>/dev/null && { print "FAIL temp directory left"; failures=1; }
[ $failures -eq 0 ] && print PASS
EOF
}

build_packages
sign_packages
run_cases | tee "$WORK/result"
grep -qx PASS "$WORK/result"
