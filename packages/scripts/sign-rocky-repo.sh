#!/usr/bin/env bash
# Controller only. Neither private custody nor GNUPGHOME goes to a builder/PV.
set -euo pipefail
export LC_ALL=C
umask 077

if [[ $# -ne 4 ]]; then
    echo "usage: $0 <repo-root|--check> <public-key> <fingerprint> <gnupg-home>" >&2
    exit 1
fi
root=$1 public=$2 fingerprint=$3 signing_home=$4
script_dir=$(cd -- "$(dirname -- "$0")" && pwd)
# shellcheck source=rocky-signing-common.sh
source "$script_dir/rocky-signing-common.sh"
for tool in rpmsign rpmkeys createrepo_c gpg gpgv python3; do
    command -v "$tool" >/dev/null
done
[[ -d "$signing_home" && ! -L "$signing_home" && \
    "$(stat -c '%u:%a' "$signing_home")" == "$(id -u):700" ]] || {
    echo "Signing requires an operator-owned, mode 0700 GnuPG home" >&2
    exit 1
}
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
_rocky_public_key "$public" "$fingerprint" "$scratch"
# An absent or mismatched secret fails before any staging artifacts change.
gpg --batch --homedir "$signing_home" --list-secret-keys \
    "$fingerprint!" > /dev/null
if [[ "$root" == --check ]]; then
    exit 0
fi
_rocky_tree "$root"
shopt -s nullglob
for arch in x86_64 aarch64; do
    repo="$root/$arch"
    rpms=("$repo"/*.rpm)
    (( ${#rpms[@]} > 0 )) || {
        echo "No RPMs for $arch" >&2
        exit 1
    }
    for package in "${rpms[@]}"; do
        GNUPGHOME="$signing_home" rpmsign --addsign \
            --define '_openpgp_sign gpg' \
            --define "_openpgp_sign_id $fingerprint!" \
            --define "_gpg_path $signing_home" \
            --define "_gpg_name $fingerprint!" \
            --define '_gpg_digest_algo sha256' "$package"
    done
    # Checksums are generated only after the RPM bytes have been signed.
    createrepo_c "$repo" > /dev/null
    gpg --batch --yes --homedir "$signing_home" \
        --local-user "$fingerprint!" --digest-algo SHA256 --armor \
        --detach-sign --output "$repo/repodata/repomd.xml.asc" \
        "$repo/repodata/repomd.xml"
done
install -m 644 "$public" "$root/RPM-GPG-KEY-f3s-rocky"
"$script_dir/verify-rocky-repo.sh" "$root" "$public" "$fingerprint"
# umask protects temporary state; public artifacts must be readable by nginx.
find "$root" -type d -exec chmod 755 {} +
find "$root" -type f -exec chmod 644 {} +
