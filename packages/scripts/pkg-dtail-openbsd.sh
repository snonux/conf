#!/bin/sh
# Build and sign an OpenBSD dtail package from pre-compiled binaries and config files.
# Run on an OpenBSD host (e.g. fishfinger). Called by the Makefile via SSH.
# The signed .tgz is left in /tmp/dtail-pkg/out/ for the Makefile to retrieve.
#
# Arguments:
#   $1 — version (e.g. 4.3.2)

set -e

VERSION="$1"
if [ -z "$VERSION" ]; then
    echo "Error: version argument missing (would build dtail-.tgz)" >&2
    exit 1
fi
NAME="dtail"
COMMENT="Distributed log tail and grep tool"
DESC="DTail is a distributed DevOps tool for tailing, grepping, catting, and
mapping across many remote machines at once via SSH."

# Stop before building anything if the key is missing: an unsigned package in
# the repository fails on every client, or gets installed with -D unsigned.
SIGNING_KEY=/etc/signify/custom-pkg.sec
if ! doas test -f "$SIGNING_KEY"; then
    echo "Error: $SIGNING_KEY not found, refusing to build an unsigned package" >&2
    exit 1
fi

WORKDIR="/tmp/${NAME}-pkg"
doas rm -rf "$WORKDIR"
mkdir -p "$WORKDIR/stage/usr/local/bin"
mkdir -p "$WORKDIR/stage/etc/dserver"
mkdir -p "$WORKDIR/stage/etc/rc.d"
mkdir -p "$WORKDIR/out"

# Place the pre-compiled binaries
for bin in dserver dcat dgrep dmap dtail dtailhealth; do
    cp "/tmp/dtail-binaries/${bin}" "$WORKDIR/stage/usr/local/bin/${bin}"
    chmod 755 "$WORKDIR/stage/usr/local/bin/${bin}"
done

# Place the key cache helper script
cp "/tmp/dtail-binaries/dserver-update-key-cache.sh" \
    "$WORKDIR/stage/usr/local/bin/dserver-update-key-cache.sh"
chmod 500 "$WORKDIR/stage/usr/local/bin/dserver-update-key-cache.sh"

# Place the config file
cp "/tmp/dtail-binaries/dtail.json" "$WORKDIR/stage/etc/dserver/dtail.json"
chmod 644 "$WORKDIR/stage/etc/dserver/dtail.json"

# Place the rc script
cp "/tmp/dtail-binaries/dserver.rc" "$WORKDIR/stage/etc/rc.d/dserver"
chmod 755 "$WORKDIR/stage/etc/rc.d/dserver"

# Packing list — all files with absolute paths
cat > "$WORKDIR/plist" <<'PLIST'
usr/local/bin/dserver
usr/local/bin/dcat
usr/local/bin/dgrep
usr/local/bin/dmap
usr/local/bin/dtail
usr/local/bin/dtailhealth
usr/local/bin/dserver-update-key-cache.sh
etc/dserver/dtail.json
etc/rc.d/dserver
PLIST

# Description file
printf '%s\n' "$DESC" > "$WORKDIR/desc"

# Build the package. FULLPKGPATH makes pkg_create emit
# "@comment pkgpath=local/dtail ftp=no". pkg_add -u only treats a repo
# package as an update candidate when its pkgpath matches the installed
# one's; with an empty pkgpath (every dtail package before 2026-09-26)
# pkg_add -u logs "Skipping dtail-... pkgpaths:" and the update needs
# pkg_delete + pkg_add. Same local/<name> scheme as pkg-openbsd.sh (gogios):
# the local/ category can never collide with an official ports pkgpath, so
# installpath (installurl) packages never replace this build or vice versa.
doas pkg_create \
    -D COMMENT="$COMMENT" \
    -D FULLPKGPATH="local/${NAME}" \
    -d "$WORKDIR/desc" \
    -f "$WORKDIR/plist" \
    -B "$WORKDIR/stage" \
    -p / \
    "$WORKDIR/out/${NAME}-${VERSION}.tgz"

# Sign, then check the result against the public key the clients use.
mkdir -p "$WORKDIR/signed"
doas pkg_sign -s signify2 -s "$SIGNING_KEY" \
    -o "$WORKDIR/signed" "$WORKDIR/out/${NAME}-${VERSION}.tgz"
signify -Vz -q -p "${SIGNING_KEY%.sec}.pub" \
    -x "$WORKDIR/signed/${NAME}-${VERSION}.tgz" -m /dev/null
mv "$WORKDIR/signed/${NAME}-${VERSION}.tgz" "$WORKDIR/out/${NAME}-${VERSION}.tgz"
rm -rf "$WORKDIR/signed"
echo "Package signed with signify"

echo "OpenBSD package ${NAME}-${VERSION} built in $WORKDIR/out/"
