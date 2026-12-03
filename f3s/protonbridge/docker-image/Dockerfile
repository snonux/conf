# Proton Mail Bridge (headless CLI) built from the pinned upstream source tag.
#
# Why self-built: shenxn/protonmail-bridge stopped publishing at 3.19.0-1
# (2025-04) and the Bridge had been running a self-updated binary from the PV
# (dot-local) ever since. Building `make build-nogui` here keeps the image's
# own launcher and bridge at the wanted version and drops the apt-get at
# container start (libfido2 is baked in).
#
# The install layout matches the old shenxn deb image on purpose, so the
# Deployment, the persisted vault (/root/.config/protonmail/bridge-v3), the
# pass/gpg keychain (/bridge-data/.gnupg, /bridge-data/.password-store) and
# the self-update dir (/root/.local/share/protonmail/bridge-v3/updates) keep
# working unchanged:
#   /usr/lib/protonmail/bridge/proton-bridge  launcher
#   /usr/lib/protonmail/bridge/bridge         bridge (started by the launcher)
#   /usr/bin/protonmail-bridge -> launcher
#
# Versions are pinned in the Justfile (tag + commit); base images by digest.

# golang 1.26.9 (go.mod: go 1.26.1, toolchain go1.26.7)
FROM docker.io/library/golang:1.26.9-trixie@sha256:f06b7122f888680048afb247c4e5f49c0069eb6c4c1ccae0f3f4834527a8d22c AS build

ARG BRIDGE_VERSION
ARG BRIDGE_COMMIT

# libsecret (docker-credential-helpers secretservice) and libfido2/libcbor/
# libssl (go-libfido2) are cgo dependencies; the Makefile links
# -lfido2 -lcbor -lssl -lcrypto from the system on Linux.
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        build-essential libsecret-1-dev libfido2-dev libcbor-dev libssl-dev \
    && rm -rf /var/lib/apt/lists/*

# Clone the tag and refuse to build if it does not point at the pinned commit.
RUN git clone --depth 1 --branch "v${BRIDGE_VERSION}" \
        https://github.com/ProtonMail/proton-bridge.git /build \
    && test "$(git -C /build rev-parse HEAD)" = "${BRIDGE_COMMIT}"

WORKDIR /build
# BRIDGE_APP_VERSION without the default "+git" suffix so the launcher
# compares as exactly ${BRIDGE_VERSION} against the PV's self-updates: an
# update of the same version is skipped and this build's bridge runs; only a
# strictly newer verified self-update would take over.
RUN make build-nogui BRIDGE_APP_VERSION="${BRIDGE_VERSION}" BUILD_ENV=prod \
    && ./bridge --version | head -3

FROM docker.io/library/debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0

ARG BRIDGE_VERSION
LABEL org.opencontainers.image.title="protonbridge" \
      org.opencontainers.image.version="${BRIDGE_VERSION}" \
      org.opencontainers.image.source="https://github.com/ProtonMail/proton-bridge"

# pass + gnupg: the Bridge keychain (pass-app helper) holding the vault key.
# socat: exposes the loopback-only IMAP/SMTP listeners on the pod network.
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates pass gnupg socat libsecret-1-0 libfido2-1 libcbor0.10 \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /build/proton-bridge /build/bridge /usr/lib/protonmail/bridge/
RUN ln -s /usr/lib/protonmail/bridge/proton-bridge /usr/bin/protonmail-bridge

EXPOSE 25/tcp 143/tcp
# The Deployment sets its own command (GNUPGHOME, socat, then this).
CMD ["protonmail-bridge", "--cli"]
