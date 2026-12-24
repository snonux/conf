#!/bin/sh
# Build and sign an OpenBSD package from a pre-compiled binary.
# Run on an OpenBSD host (e.g. fishfinger). Called by the Makefile via SSH.
# The signed .tgz is left in /tmp/<name>-pkg/out/ for the Makefile to retrieve.
#
# Arguments:
#   $1 — package name (e.g. gogios)
#   $2 — version (e.g. 1.4.1)
#   $3 — one-line comment
#   $4 — description

set -e

NAME="$1"
VERSION="$2"
COMMENT="$3"
DESC="$4"

# Stop before building anything if the key is missing: an unsigned package in
# the repository fails on every client, or gets installed with -D unsigned.
SIGNING_KEY=/etc/signify/custom-pkg.sec
if ! doas test -f "$SIGNING_KEY"; then
    echo "Error: $SIGNING_KEY not found, refusing to build an unsigned package" >&2
    exit 1
fi

WORKDIR="/tmp/${NAME}-pkg"
doas rm -rf "$WORKDIR"
mkdir -p "$WORKDIR/stage/usr/local/bin" "$WORKDIR/out"

# Place the pre-compiled binary
cp "/tmp/${NAME}" "$WORKDIR/stage/usr/local/bin/${NAME}"
chmod 755 "$WORKDIR/stage/usr/local/bin/${NAME}"

# Packing list
printf 'usr/local/bin/%s\n' "$NAME" > "$WORKDIR/plist"

# Description file
printf '%s\n' "$DESC" > "$WORKDIR/desc"

# Build the package. FULLPKGPATH makes pkg_create emit a proper
# "@comment pkgpath=... ftp=no" line, which is what "pkg_add -u" uses to
# recognize different versions of this package as update candidates of
# each other — without it, pkg_add treats them as unrelated look-alikes
# and silently skips the upgrade (seen with gogios 1.4.3 -> 1.4.4).
# pkg-dtail-openbsd.sh uses the same local/<name> scheme; local/ never
# collides with an official ports pkgpath.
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
