# keybr.com built from a pinned upstream commit.
#
# Why self-built: ryanrhymes/keybr only ever published :latest (2023-11) and
# upstream aradzie/keybr.com has no tags, releases or image. The commit is
# pinned in the Justfile and checked here; base images are pinned by digest.
#
# Upstream's own Dockerfile runs the whole monorepo with `npm run
# start-docker`. Not copied as-is on purpose:
# - start-docker runs packages/devenv/lib/initdb.ts first, which also creates
#   a demo login (user@localhost, token "xyz") reachable at /login/xyz. On a
#   public instance that is an open account, so it is not run.
# - webpack bundles the whole server into root/lib and SQLite is node's
#   built-in node:sqlite, so the runtime only needs root/ (bundle + public
#   assets) and plain node: no node_modules, no dev toolchain.

FROM docker.io/library/node:26.14.0-trixie@sha256:6d0ae40489ede3f88e546051a5cfb39e4f84390909f8966590da1956b37ad65c AS build

ARG KEYBR_COMMIT

WORKDIR /src
RUN git init -q . \
    && git remote add origin https://github.com/aradzie/keybr.com.git \
    && git fetch -q --depth 1 origin "${KEYBR_COMMIT}" \
    && git checkout -q FETCH_HEAD \
    && test "$(git rev-parse HEAD)" = "${KEYBR_COMMIT}"

# Same steps as upstream's Dockerfile (npm ci, compile, production build).
RUN npm ci && npm run compile && npm run build

FROM docker.io/library/node:26.14.0-trixie-slim@sha256:0266f6c9d930c7e62881a56f737231ea23fc02b0e96703da0784a09032f71389

ARG KEYBR_COMMIT
LABEL org.opencontainers.image.title="keybr" \
      org.opencontainers.image.revision="${KEYBR_COMMIT}" \
      org.opencontainers.image.source="https://github.com/aradzie/keybr.com"

ENV NODE_ENV=production
WORKDIR /app
# root/_config.js sets PUBLIC_DIR to /app/public next to the bundle.
COPY --from=build /src/root /app

USER node
EXPOSE 3000
CMD ["node", "--enable-source-maps", "/app/index.js"]
