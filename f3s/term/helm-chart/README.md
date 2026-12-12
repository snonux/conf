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

Image `registry.lan.buetow.org:30001/term:20261212-2` pinned to digest
`sha256:61f9589faa789bea983cdd6d3400f659a90a1353315848c36b293ed9ce5bc580`.
The build removes the empty `~/.config/fish/conf.d`
that fish leaves behind, so `home_fish` creates the symlink in an image
that has no directory to rename. The entrypoint expects the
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

## End-to-end check

`just e2e` in `f3s/term/docker-image` runs `f3s/term/e2e/term_e2e.py`
against both names. For each name it checks DNS (the public name at
blowfish and fishfinger, and both the A and the AAAA through triggerfish
unbound on `10.30.0.1` and `10.20.0.1`; `do-ip6: no` does not stop AAAA
answers, and the lab listener is queried on the router when this
machine is refused), the certificate
name and that it is still inside its validity window, an unauthenticated
`401`, then a basic-auth ttyd session: `GET /token`, a `/ws` upgrade with
subprotocol `tty`, and the init JSON frame. It waits for a fish prompt,
runs `command -v tmux hx gofumpt` and `git -C ~/git/dotfiles rev-parse HEAD`,
and requires that commit to be Forgejo `master`. The password comes from
foostore (`pass/term.f3s.buetow.org.txt`, with the other f3s site
logins) and is not printed. `--bad-password`
uses a dummy password so the script exits non-zero at `GET /token`.

Gogios stays the passive monitor: its HTTPS checks for
`term.f3s.buetow.org` expect `HTTP/1.1 401` and do not open a shell.
