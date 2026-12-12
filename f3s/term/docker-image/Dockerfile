# term: Fedora web terminal (ttyd + fish + the homelab Go tools).
#
# The base is Fedora 45's amd64 manifest, pinned by digest. linux/amd64 is
# also requested in the Justfile. A newer base means a new digest here and a
# new REVISION there; a tag is never reused.
#
# Root compiles conf's gonf from a bind mount and runs pkg_term (task ey4):
# packages, user paul (fish, uid 1000 on a fresh image), and the pinned ttyd.
# The module is not copied into a layer. Go is installed first only so that
# compile can run; pkg_term installs the same golang package and the rest.
#
# Paul then clones dotfiles over a Podman SSH mount (the agent socket, not a
# key file), plants the stubs update::tools requires, and runs that function
# from the checkout. The hexai stub is what makes the function also install
# hexai-lsp-server, hexai-tmux-action, hexai-mcp-server, ask, and nask.
# git.buetow.org is the vanity URL; its go-import page names github.com, and
# earth fetches those clones over SSH, so https://github.com/ is rewritten
# to git@github.com: for this RUN only. The dotfiles gonf binary replaces
# the one update::tools installed (git.buetow.org/gonf has no home_term).
# The stubs are empty executables: go install refuses to overwrite a
# non-empty file that is not an object file. loadbars links veandco/go-sdl2,
# so the image has gcc, pkg-config, and SDL2 for that cgo build.
# The checkout, module cache, gitconfig, and GitHub known_hosts are removed
# before the layer is committed.
#
# Every start, as paul, clones dotfiles from in-cluster Forgejo and applies
# home_term with that baked binary. Changed dotfile contents apply on the
# next start. A new gonf task needs a new image. update::tools and dnf do
# not run on start.

FROM registry.fedoraproject.org/fedora@sha256:ca742fa57dc370e20ea71d18b362d94fef383e25defe303612d5ce40ecb58160

LABEL org.opencontainers.image.title="term" \
      org.opencontainers.image.description="Web terminal: ttyd, fish, and the homelab Go tools" \
      org.opencontainers.image.base.name="registry.fedoraproject.org/fedora" \
      org.opencontainers.image.base.digest="sha256:ca742fa57dc370e20ea71d18b362d94fef383e25defe303612d5ce40ecb58160"

# Local toolchain: Fedora's golang is newer than the go line in go.mod, and
# a downloaded toolchain would be a second, unpinned Go.
ENV GOTOOLCHAIN=local

COPY <<'EOF' /usr/local/bin/term-entrypoint
#!/bin/sh
# Runs as paul on every start. The deploy key and known_hosts are mounted
# read-only by the pod; they are not baked into the image. OpenSSH rejects a
# key the user does not own or that is not mode 0600, and a Kubernetes secret
# is often root-owned or mode 0444, so the key is copied to a 0600 file and
# removed after the clone.
#
# -F /dev/null skips ~/.ssh/config. home_term installs one whose
# "Host *.buetow.org" sets Port 2, and a later start would otherwise use it.
# The clone URL carries port 2222 itself.
#
# known_hosts must contain an unhashed line for
# [forgejo-ssh.services.svc.cluster.local]:2222. OpenSSH brackets a non-22
# port. StrictHostKeyChecking=yes, so a missing line fails the start.
#
# home_term applies the clone with the gonf binary baked at build time.
# update::tools and dnf are build steps, not start steps. A failure of the
# clone or of home_term exits before ttyd.
set -eu

key=/run/secrets/dotfiles/key
hosts=/run/secrets/dotfiles/known_hosts
if [ ! -r "$key" ] || [ ! -r "$hosts" ]; then
    printf 'term: mount the deploy key at %s and known_hosts at %s\n' "$key" "$hosts" >&2
    exit 1
fi

tmpkey=$(mktemp)
trap 'rm -f "$tmpkey"' EXIT
cp "$key" "$tmpkey"
chmod 600 "$tmpkey"

export HOME=/home/paul
export GIT_TERMINAL_PROMPT=0
export GIT_SSH_COMMAND="ssh -F /dev/null -i $tmpkey -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile=$hosts"

mkdir -p /home/paul/git
rm -rf /home/paul/git/dotfiles
git clone ssh://git@forgejo-ssh.services.svc.cluster.local:2222/snonux/dotfiles.git /home/paul/git/dotfiles

export GONF_DOTFILES_ROOT=/home/paul/git/dotfiles
/home/paul/go/bin/gonf home_term

rm -f "$tmpkey"
trap - EXIT
exec ttyd -W -i 0.0.0.0 -p 7681 fish
EOF

RUN --mount=type=bind,source=gonf,target=/src/gonf,ro <<'EOF'
set -eu
# Fedora's golang, so the compile and pkg_term agree on the toolchain.
# CGO_ENABLED=0: the module is pure Go, and the base image has no gcc.
# -mod=readonly: the bind mount is read-only, so go must not rewrite go.sum.
dnf install -y golang git
mkdir -p /tmp/root-gocache /tmp/root-gomod
GOCACHE=/tmp/root-gocache GOMODCACHE=/tmp/root-gomod CGO_ENABLED=0 GOFLAGS=-mod=readonly \
    go -C /src/gonf build -o /tmp/conf-gonf ./cmd/gonf
cd /tmp
/tmp/conf-gonf pkg_term
test -x /usr/bin/fish
test -x /usr/bin/go
test -x /usr/bin/git
test -x /usr/bin/ssh
test -x /usr/local/bin/ttyd
ttyd --version
uid=$(id -u paul)
if [ "$uid" != 1000 ]; then
    echo "term: paul is uid ${uid}; the SSH mount in the next step is pinned to 1000" >&2
    exit 1
fi
shell=$(getent passwd paul | cut -d: -f7)
if [ "$shell" != /usr/bin/fish ]; then
    echo "term: paul shell is ${shell}, want /usr/bin/fish" >&2
    exit 1
fi
# pkg_term writes passwordless sudo. A wrong mode makes sudo ignore the
# drop-in, and a password prompt would hang a later pod check.
visudo -cf /etc/sudoers.d/paul
mode=$(stat -c %a /etc/sudoers.d/paul)
if [ "$mode" != 440 ]; then
    echo "term: /etc/sudoers.d/paul mode is ${mode}, want 440" >&2
    exit 1
fi
root_id=$(runuser -u paul -- sudo -n id -u)
if [ "$root_id" != 0 ]; then
    echo "term: sudo -n id -u printed ${root_id}, want 0" >&2
    exit 1
fi
chmod 755 /usr/local/bin/term-entrypoint
rm -rf /tmp/conf-gonf /tmp/root-gocache /tmp/root-gomod /root/go /root/.cache/go-build
dnf clean all
rm -rf /var/cache/dnf /var/cache/libdnf5
EOF

# PATH includes Paul's Go bin so a start that overrides the entrypoint (and
# therefore never runs home_term) still finds the tools. fish_user_paths is
# set later, when the cloned dotfiles' fish config runs. HOME and GOPATH are
# set only after pkg_term creates the account: an earlier HOME=/home/paul
# would make the root compile create that tree as root.
ENV PATH="/home/paul/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin" \
    HOME=/home/paul \
    GOPATH=/home/paul/go

# loadbars imports veandco/go-sdl2, which compiles only with cgo. pkg_term
# does not install a C toolchain. SDL2 stays in the image so the binary can
# load its shared library; gcc and the headers are the build half of that.
USER root
# socat is the term pod's loopback relay to Proton Bridge. The Bridge
# certificate names only 127.0.0.1, so aerc cannot dial the Service name.
RUN dnf install -y gcc pkgconf-pkg-config SDL2 SDL2-devel socat \
    && dnf clean all \
    && rm -rf /var/cache/dnf /var/cache/libdnf5

USER paul
WORKDIR /home/paul

# uid/gid 1000 matches the paul account pkg_term just created. The socket is
# mode 0600 so only that user can use the agent. The key itself stays on the
# host; Buildah forwards the agent and nothing from ~/.ssh is copied.
RUN --mount=type=ssh,uid=1000,gid=1000,mode=0600 <<'EOF'
set -eu

if [ -z "${SSH_AUTH_SOCK:-}" ] || [ ! -S "$SSH_AUTH_SOCK" ]; then
    echo "term: Podman SSH mount is missing; build with --ssh default" >&2
    exit 1
fi

export HOME=/home/paul
export GOPATH=/home/paul/go
export GOBIN=/home/paul/go/bin
export GOPRIVATE=git.buetow.org
export GONOSUMDB=git.buetow.org
export GOCACHE=/tmp/gocache
export GOMODCACHE=/tmp/gomod
# loadbars needs cgo. The other tools are pure Go and still build with it on.
export CGO_ENABLED=1
export GIT_TERMINAL_PROMPT=0
export GIT_CONFIG_GLOBAL=/tmp/gitconfig
# -F /dev/null: no ~/.ssh/config. accept-new records GitHub in /tmp, which
# this RUN deletes. BatchMode fails the build instead of prompting.
export GIT_SSH_COMMAND="ssh -F /dev/null -o BatchMode=yes -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile=/tmp/known_hosts"
git config --global url."git@github.com:".insteadOf "https://github.com/"

mkdir -p /tmp/gocache /tmp/gomod "$HOME/go/bin" /tmp/gobin
# update::tools starts every go install at once. One flock so a single
# compile runs at a time; sixteen together exhaust the build host. The real
# go is the absolute path: a wrapper named "go" on PATH would deadlock if
# the toolchain re-exec'd itself through PATH while holding the lock.
cat > /tmp/gobin/go << 'EOS'
#!/bin/sh
exec flock /tmp/go-install.lock /usr/bin/go "$@"
EOS
chmod 755 /tmp/gobin/go

git clone --depth 1 git@github.com:snonux/dotfiles.git /tmp/dotfiles

plant_stubs() {
    # Empty, not a shell script. go install overwrites a zero-length file and
    # refuses a non-empty one that is not an object file.
    for prog in hexai tasksamurai timesamurai gt loadbars foostore gonf; do
        : > "$HOME/go/bin/$prog"
        chmod 755 "$HOME/go/bin/$prog"
    done
}

plant_stubs
# The wrapper is first on PATH for this RUN only. It is deleted below, so
# the image's go is /usr/bin/go.
export PATH="/tmp/gobin:$HOME/go/bin:/usr/local/bin:/usr/bin:/bin"
fish -c 'source /tmp/dotfiles/fish/conf.d/update.fish; update::tools'

# home_term lives in the dotfiles module. update::tools installed
# git.buetow.org/gonf, which does not have that task.
(
    cd /tmp/dotfiles/gonf
    /usr/bin/go build -o "$HOME/go/bin/gonf" ./cmd/gonf
)
list=$(/home/paul/go/bin/gonf -list)
printf '%s\n' "$list" | grep -q home_term

# The module cache is mode 0444/0555. rm cannot unlink those files until
# the owner adds write permission.
clean_build_tree() {
    for dir in /tmp/dotfiles /tmp/gocache /tmp/gomod /tmp/gobin "$HOME/go/pkg" "$HOME/.cache"; do
        if [ -d "$dir" ]; then
            chmod -R u+w "$dir"
            rm -rf "$dir"
        fi
    done
    rm -f /tmp/gitconfig /tmp/known_hosts /tmp/go-install.lock
}
clean_build_tree

assert_installed() {
    for prog in gofumpt mage golangci-lint goimports hexai hexai-lsp-server \
        hexai-tmux-action hexai-mcp-server ask nask tasksamurai timesamurai \
        gt loadbars foostore gonf; do
        test -x "$HOME/go/bin/$prog"
        size=$(stat -c%s "$HOME/go/bin/$prog")
        if [ "$size" -lt 1000 ]; then
            echo "term: $prog is still a stub (${size} bytes)" >&2
            exit 1
        fi
    done
}

assert_absent() {
    for prog in cursor-agent claude grok npm yarn; do
        if command -v "$prog" >/dev/null 2>&1; then
            echo "term: $prog must not be installed" >&2
            exit 1
        fi
    done
}

assert_installed
assert_absent
if ldd "$HOME/go/bin/loadbars" | grep -q 'not found'; then
    echo "term: loadbars is missing a shared library" >&2
    ldd "$HOME/go/bin/loadbars" >&2
    exit 1
fi
if find "$HOME" \( -name 'id_rsa' -o -name 'id_ed25519' -o -name 'known_hosts' -o -name '*.pem' \) | grep -q .; then
    echo "term: SSH material left under $HOME" >&2
    exit 1
fi
EOF

USER paul
# fish leaves an empty ~/.config/fish/conf.d during the tool build.
# home_term replaces that directory with a symlink, and containerd's
# overlay cannot rename a directory that still has a lower layer.
# Removing it here leaves the published image with no conf.d to rename.
RUN rmdir /home/paul/.config/fish/conf.d 2>/dev/null || true
EXPOSE 7681
ENTRYPOINT ["/usr/local/bin/term-entrypoint"]
