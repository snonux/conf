#!/usr/bin/env bash
# Offline gate: trust exactly the supplied public identity, never the login DB.
set -euo pipefail
export LC_ALL=C

if [[ $# -ne 3 ]]; then
    echo "usage: $0 <repo-root> <public-key> <fingerprint>" >&2
    exit 1
fi
root=$1 public=$2 fingerprint=$3
script_dir=$(cd -- "$(dirname -- "$0")" && pwd)
# shellcheck source=rocky-signing-common.sh
source "$script_dir/rocky-signing-common.sh"
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
_rocky_tree "$root"
_rocky_public_key "$public" "$fingerprint" "$scratch"
mkdir "$scratch/rpmdb"
rpm --define '_keyring rpmdb' --dbpath "$scratch/rpmdb" --initdb
rpmkeys --define '_keyring rpmdb' --dbpath "$scratch/rpmdb" --import "$public"
shopt -s nullglob
for arch in x86_64 aarch64; do
    repo="$root/$arch"
    rpms=("$repo"/*.rpm)
    (( ${#rpms[@]} > 0 )) || {
        echo "No RPMs for $arch" >&2
        exit 1
    }
    gpgv --homedir "$scratch/gpg" --keyring "$scratch/public.gpg" \
        "$repo/repodata/repomd.xml.asc" "$repo/repodata/repomd.xml"
    python3 "$script_dir/verify-rocky-metadata.py" "$repo"
    for package in "${rpms[@]}"; do
        # RPM 4 can return success for an unsigned, digest-only package.
        # Require a verified signature as well as successful digest checking.
        result=$(rpmkeys --define '_keyring rpmdb' --dbpath "$scratch/rpmdb" \
            --define '_pkgverify_level all' --checksig "$package")
        [[ "$result" == *": digests signatures OK" ]] || {
            echo "RPM lacks a valid trusted signature: $package" >&2
            exit 1
        }
    done
done
echo "Verified signed Rocky RPMs and repository metadata"
