#!/bin/sh
# FreeBSD PV-side promotion; input has passed the controller's pinned gate.
# Keep the previous generation for explicit rollback. Never erase the live tree.
set -eu

if [ "$#" -ne 2 ]; then
    echo "usage: $0 <verified-stage> <destination>" >&2
    exit 1
fi
stage=$1 destination=$2
previous="$destination.previous"
test -d "$stage"
test ! -L "$stage"
test -f "$stage/RPM-GPG-KEY-f3s-rocky"
for arch in x86_64 aarch64; do
    test -s "$stage/$arch/repodata/repomd.xml.asc"
done
parent=$(dirname -- "$destination")
mkdir -p "$parent"
lock="$destination.publish-lock"
mkdir -m 700 "$lock"
next=
restore=no
cleanup() {
    status=$?
    trap - EXIT HUP INT TERM
    if [ "$restore" = yes ] && [ -d "$previous" ] &&
        [ ! -e "$destination" ]; then
        mv "$previous" "$destination" || status=1
    fi
    if [ -n "$next" ]; then
        rm -rf -- "$next"
    fi
    rmdir "$lock" || status=1
    exit "$status"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
test ! -L "$destination"
# Operator must retain/archive an earlier rollback generation first.
test ! -e "$previous"
test ! -L "$previous"
next=$(mktemp -d "$parent/.rocky-incoming.XXXXXXXX")
cp -R "$stage/." "$next/"
chmod 755 "$next"
if [ -e "$destination" ]; then
    test -d "$destination"
    restore=yes
    mv "$destination" "$previous"
fi
# Same-filesystem renames; interruption between them rolls the old tree back.
mv "$next" "$destination"
restore=no
echo "Published $destination; previous generation retained at $previous"
