#!/usr/bin/env bash
# Shared public-key validation for the controller's signing/verification gates.
# Callers own the private scratch directory and its cleanup.

_rocky_public_key() {
    local public=$1 fingerprint=$2 scratch=$3 identity
    [[ "$fingerprint" =~ ^[A-F0-9]{40}$ ]] || {
        echo "Expected a full uppercase OpenPGP fingerprint" >&2
        return 1
    }
    mkdir -m 700 "$scratch/gpg"
    gpg --batch --quiet --homedir "$scratch/gpg" --import "$public"
    identity=$(gpg --batch --homedir "$scratch/gpg" --with-colons \
        --list-keys | awk -F: '
        $1 == "pub" { primary = 1; count++ }
        $1 == "fpr" && primary { print $10; primary = 0 }
        END { if (count != 1) exit 1 }')
    [[ "$identity" == "$fingerprint" ]] || {
        echo "Public signing key does not match the pinned fingerprint" >&2
        return 1
    }
    gpg --batch --homedir "$scratch/gpg" --export "$fingerprint" \
        > "$scratch/public.gpg"
}

_rocky_tree() {
    local root=$1
    [[ -d "$root" && ! -L "$root" ]] || return 1
    # Never follow an artifact out of the reviewed staging tree.
    [[ -z "$(find "$root" -type l -print -quit)" ]] || {
        echo "Symlink in Rocky staging tree" >&2
        return 1
    }
}
