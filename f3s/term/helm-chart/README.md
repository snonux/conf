# term

Web terminal on two names. Namespace `services`, Argo CD app `term`.

- `https://term.f3s.buetow.org` is the public name. Traefik router
  `term-ingress` listens on entrypoint `web` (plain HTTP). TLS ends at
  relayd on the OpenBSD frontends; the name is in `f3sHosts`, so DNS,
  the ACME certificate and the relayd route come from the frontend recipes.
- `https://term.f3s.lan.buetow.org` is the LAN name. Traefik router
  `term-ingress-lan` listens on entrypoint `websecure` with TLS secret
  `f3s-lan-tls` (already in `services`).

Both routers use the basicAuth middleware. The public name is a shell
with the same login as the LAN name.

Image `registry.lan.buetow.org:30001/term:20261212-1` pinned to digest
`sha256:1387cf5864e028f8762a67a23670bf372e1ba2e694b6b64bdf1a600809812cf6`.
The container command runs `rmdir` on `~/.config/fish/conf.d` before
the entrypoint. That directory is empty in the image, and `home_fish`
replaces it with a symlink. containerd's overlay has no `redirect_dir`,
so a copy-up still leaves a merged directory and the rename returns
EXDEV, which exits the entrypoint before ttyd. `rmdir` writes a
whiteout and `home_term` creates the symlink. The next image tag
removes the directory during the build. The entrypoint expects the
mounts below, runs `home_term`, and execs
`ttyd -W -i 0.0.0.0 -p 7681 fish` as user paul (uid 1000). At start it clones
`ssh://git@forgejo-ssh.services.svc.cluster.local:2222/snonux/dotfiles.git`.

## Secrets not in git

The chart only refers to these three Secrets. It does not define them, and
their values are not written down here.

1. `term-basic-auth` in `services`, key `users`: htpasswd contents for the
   Traefik basicAuth middleware `term-basic-auth`. The public ingress and
   the LAN ingress both point at that middleware.
2. `term-dotfiles`, key `key`: a read-only Forgejo deploy key for
   `snonux/dotfiles`, mounted at `/run/secrets/dotfiles/key` (mode 0444).
   The entrypoint runs as uid 1000, so it has to be able to read that file;
   it copies the key to a mode 0600 temp file because OpenSSH rejects a
   root-owned mount. The same Secret's key `known_hosts` is mounted at
   `/run/secrets/dotfiles/known_hosts` and must be an unhashed line for
   `[forgejo-ssh.services.svc.cluster.local]:2222`.
3. `term-lab-ssh`, key `id_ed25519`: a separate lab SSH key. The init
   container mounts this Secret read-only at `/run/secrets/lab-ssh` and
   copies `id_ed25519` onto an emptyDir at `/home/paul/.ssh/id_ed25519`.
   The init container runs as root and only copies and chowns that
   emptyDir (`1000:1000`, directory mode `0700`, key mode `0600`). The
   term container mounts the same emptyDir writable and leaves the Secret
   on the init container. `home_ssh` can write `~/.ssh/config` because the
   directory is a writable emptyDir owned by uid 1000, and the key file
   there is mode 0600. OpenSSH will not use a root-owned key, and the
   entrypoint does not copy this file.
