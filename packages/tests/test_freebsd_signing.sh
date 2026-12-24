#!/bin/sh
# Native regression test for the signed FreeBSD catalog: freebsd-repo.sh with
# sign-freebsd-repo.py as the controller, and real pkg(8) clients.
#
# Needs FreeBSD with pkg(8), python3 and passwordless doas (production runs
# freebsd-repo.sh as root). Run it as an ordinary user, e.g. on f0:
#   job=$(ssh -p 22 f0.lan.buetow.org 'mktemp -d /tmp/sign-test.XXXXXXXXXX')
#   scp -P 22 packages/scripts/freebsd-repo.sh packages/scripts/sign-freebsd-repo.py \
#       packages/tests/test_freebsd_signing.sh "f0.lan.buetow.org:$job/"
#   ssh -p 22 f0.lan.buetow.org "sh $job/test_freebsd_signing.sh $job; rm -rf $job"
#
# All keys are throwaway ones made here; the live repository, the host's
# package database and the real signing key are not touched.
set -eu

fail() { printf 'FAIL: %s\n' "$*" >&2; test ! -s "$work/out" || cat "$work/out" >&2; exit 1; }

test "$#" -eq 1 || { echo 'Usage: test_freebsd_signing.sh SCRIPTS_DIR' >&2; exit 1; }
scripts=$(cd "$1" && pwd)
python=$(command -v python3 || command -v python3.12)
work=$(mktemp -d /tmp/freebsd-sign-test.XXXXXXXXXX)
server=''
trap 'test -z "$server" || kill "$server"; doas rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM
repo=$work/repo
mkdir -p "$repo/All" "$work/job" "$work/plain"
cp "$scripts/freebsd-repo.sh" "$work/job/"
cp "$scripts/freebsd-repo.sh" "$work/plain/"

make_key() {
    openssl genrsa -out "$work/$1.key" 2048 2>/dev/null
    openssl rsa -in "$work/$1.key" -pubout -out "$work/$1.pub" 2>/dev/null
}
make_key good
make_key other
cp "$work/good.pub" "$work/job/freebsd-repo.pub"

# make_pkg NAME VERSION OUTDIR [NOTE]: a minimal one-file package.
make_pkg() {
    dir=$(mktemp -d "$work/build.XXXXXX")
    mkdir -p "$dir/stage/usr/local/share/$1" "$dir/meta"
    printf '%s %s%s\n' "$1" "$2" "${4:-}" > "$dir/stage/usr/local/share/$1/version"
    printf '{"name":"%s","version":"%s","origin":"local/%s",%s}\n' "$1" "$2" "$1" \
        '"comment":"fixture","desc":"fixture","maintainer":"fixture@example.invalid","www":"https://example.invalid","prefix":"/usr/local"' \
        > "$dir/meta/+MANIFEST"
    printf 'share/%s/version\n' "$1" > "$dir/plist"
    pkg create -m "$dir/meta" -p "$dir/plist" -r "$dir/stage" -o "$3"
}

# controller KEY ARGS... -- COMMAND...
controller() {
    key=$1
    shift
    "$python" "$scripts/sign-freebsd-repo.py" --key "$work/$key.key" --public "$work/$key.pub" "$@"
}

catalog_sum() { cat "$repo/data.pkg" "$repo/packagesite.pkg" "$repo/meta.conf" "$repo/meta" | sha256 -q; }

# refused REASON COMMAND...: fails for that reason and changes nothing.
refused() {
    reason=$1
    shift
    before=$(catalog_sum)
    if "$@" > "$work/out" 2>&1; then fail "succeeded: $reason"; fi
    grep -q "$reason" "$work/out" || fail "wrong reason, wanted: $reason"
    test "$(catalog_sum)" = "$before" || fail "catalog changed: $reason"
    left=$(find "$repo" -name '.catalog*' -o -name '.publish*')
    test -z "$left" || fail "left behind: $left"
}

# Clients read the repository over HTTP, as in production: with a file: URL
# pkg installs packages from the directory without comparing their checksum.
"$python" - "$work" > "$work/port" 2> /dev/null <<'EOF' &
import functools, http.server, sys
handler = functools.partial(http.server.SimpleHTTPRequestHandler, directory=sys.argv[1])
server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler)
print(server.server_address[1], flush=True)
server.serve_forever()
EOF
server=$!
waited=0
until test -s "$work/port"; do
    test "$waited" -lt 50 || fail 'the test web server did not start'
    sleep 0.2
    waited=$((waited + 1))
done
base=http://127.0.0.1:$(cat "$work/port")

# client_repo NAME PUBLIC-KEY|none: a fresh client of $work/NAME, that trust.
client_repo() {
    rm -rf "$work/client"
    mkdir -p "$work/client/repos" "$work/client/root" "$work/client/db" "$work/client/cache" \
        "$work/client/trust/trusted" "$work/client/trust/revoked"
    signature='signature_type: "NONE"'
    if test "$2" != none; then
        printf 'function: "sha256"\nfingerprint: "%s"\n' "$(sha256 -q "$2")" > "$work/client/trust/trusted/test"
        signature="signature_type: \"fingerprints\", fingerprints: \"$work/client/trust\""
    fi
    printf 'fixture: { url: "%s", mirror_type: "NONE", %s, enabled: yes }\n' "$base/$1" "$signature" \
        > "$work/client/repos/fixture.conf"
}
client() {
    INSTALL_AS_USER=true pkg -R "$work/client/repos" -r "$work/client/root" \
        -o PKG_DBDIR="$work/client/db" -o PKG_CACHEDIR="$work/client/cache" "$@" > "$work/out" 2>&1
}

# client_rejects PACKAGE WHY: `pkg update` exits 0 after it refused a
# signature, so check what matters: the catalog is not used at all.
client_rejects() {
    client update -f || true
    cp "$work/out" "$work/update.out"
    if client rquery '%n' "$1"; then fail "client reads the catalog: $2"; fi
    if client install -y "$1"; then fail "client installed $1: $2"; fi
    not_installed "$1" "$2"
}

# not_installed PACKAGE WHY: `pkg query` also exits 0 with no packages at all.
not_installed() {
    test ! -e "$work/client/root/usr/local/share/$1/version" || fail "$1 is installed: $2"
}

tool="doas /bin/sh $work/job/freebsd-repo.sh"
make_pkg alpha 1.0 "$repo/All"
make_pkg beta 2.0 "$repo/All"
sh "$work/plain/freebsd-repo.sh" index "$repo" > "$work/out"

# --- First signing: every existing package must be reviewed.
refused 'beta-2.0 changed or is new' controller good --allow-file "$repo/All/alpha-1.0.pkg" -- $tool index "$repo"
controller good --allow-file "$repo/All/alpha-1.0.pkg" --allow-file "$repo/All/beta-2.0.pkg" -- $tool index "$repo" > "$work/out" 2>&1 \
    || fail 'first signing failed'

# --- Clients: pinned key accepts, another pin refuses, an old client works.
client_repo repo "$work/good.pub"
client update -f || fail 'client refused the signed catalog'
client install -y alpha || fail 'client did not install from the signed catalog'
client_repo repo "$work/other.pub"
client_rejects alpha 'signed by another key'
grep -q 'No trusted public keys found' "$work/update.out" || fail 'other key: wrong reason'
client_repo repo none
client update -f || fail 'client without signature checks cannot read the catalog'
client install -y beta || fail 'client without signature checks cannot install'

# --- Publishing one package needs no review of the unchanged ones.
make_pkg gamma 3.0 "$work"
refused 'gamma-3.0 changed or is new' controller good -- $tool add "$work/gamma-3.0.pkg" "$repo"
doas rm "$repo/All/gamma-3.0.pkg"
controller good --allow-name gamma -- $tool add "$work/gamma-3.0.pkg" "$repo" > "$work/out" 2>&1 \
    || fail 'publishing gamma failed'
controller good -- $tool index "$repo" > "$work/out" 2>&1 || fail 're-index of a signed repo failed'
client_repo repo "$work/good.pub"
client update -f && client install -y gamma || fail 'client did not install gamma'

# --- Attacks on the storage: none gets signed or installed.
cp "$repo/All/alpha-1.0.pkg" "$work/alpha.saved"
make_pkg alpha 1.0 "$work/evil" ' evil'
doas cp "$work/evil/alpha-1.0.pkg" "$repo/All/alpha-1.0.pkg"
refused 'alpha-1.0 changed or is new' controller good -- $tool index "$repo"
refused 'alpha-1.0 changed or is new' controller good --allow-name gamma -- $tool index "$repo"
client_repo repo "$work/good.pub"
client update -f || fail 'client refused the untouched catalog'
if client install -y alpha; then fail 'client installed a swapped package'; fi
not_installed alpha 'swapped package'
mkdir -p "$work/forged/All"
cp "$work/evil/alpha-1.0.pkg" "$work/forged/All/"
sh "$work/plain/freebsd-repo.sh" index "$work/forged" > "$work/out"
client_repo forged "$work/good.pub"
client_rejects alpha 'unsigned catalog'
doas cp "$work/alpha.saved" "$repo/All/alpha-1.0.pkg"

# --- Mistakes on our side keep the signed catalog.
refused 'The live catalog is signed' doas /bin/sh "$work/plain/freebsd-repo.sh" index "$repo"
refused 'did not sign' sh -c "$tool index '$repo' < /dev/null"
refused 'signature this key did not make' controller other -- $tool index "$repo"
cp "$work/good.pub" "$work/mixed.pub"
cp "$work/other.key" "$work/mixed.key"
refused 'does not match' controller mixed -- $tool index "$repo"
controller good -- $tool index "$repo" > "$work/out" 2>&1 || fail 'signing broke after the refused runs'

printf 'PASS signed catalog: first signing, publishing, clients, attacks and mistakes\n'
