# Package signing keys

The public halves live here. The private keys stay on earth, outside the
checkout; frontends, the package storage, build hosts and the nginx pod only
ever get public keys and signed files.

| Repository | Public key | Private key on earth | Backup in foostore (Password field) |
|---|---|---|---|
| FreeBSD, RSA-4096 | `freebsd-repo.pub` | `freebsd-repo.key` | `Infra/pkgrepo-freebsd-rsa.pem.b64` |
| Rocky, RSA-4096 OpenPGP | `rocky-rpm.pub` | `gnupg/`, export `rocky-rpm.sec.asc` | `Infra/pkgrepo-rocky-rpm.asc.b64` |

Private files are in `~/.local/share/f3s-package-signing` (0700, files 0600).
They are not encrypted there: protect earth's account and disk. The backups
are base64 of the whole file. On 2026-12-24 both were read back and matched.

OpenBSD packages are signed with signify on fishfinger and NetBSD packages are
not signed; neither uses this directory yet.

## What is signed

- **FreeBSD**: the catalog, which carries the checksum of every package.
  `make pkg-freebsd`, `dtail-freebsd-publish` and `freebsd-reindex` run
  `freebsd-repo.sh` on f0 through `sign-freebsd-repo.py` on earth. It refuses
  to sign when a package other than the one being published differs from the
  last signed catalog. Allow a reviewed local copy with
  `FREEBSD_SIGN_ARGS='--allow-file=PATH'`.
  Clients pin the SHA-256 of `freebsd-repo.pub`
  (`f3s/freebsd-hosts/base/pkg-custom.fingerprint`, gonf task
  `freebsd_base_pkg_repo`).
- **Rocky**: every RPM and the repodata; see
  [the Rocky runbook](../../f3s/docs/rocky-rpm-signing.md).

Note that `pkg update` exits 0 after it refused a signature: it prints
"No trusted public keys found" and keeps the last good catalog.

## Restore a private key

Only when the file is missing. Never print it or pass it as an argument:

```bash
umask 077
custody=~/.local/share/f3s-package-signing
foostore read --field Password --exact --raw --non-interactive -- \
    Infra/pkgrepo-freebsd-rsa.pem.b64 | base64 --decode > "$custody/freebsd-repo.key"
openssl pkey -in "$custody/freebsd-repo.key" -pubout | cmp - packages/keys/freebsd-repo.pub
```

For Rocky, restore `rocky-rpm.sec.asc` the same way, import it into
`$custody/gnupg` (not the login keyring) and compare the full fingerprint with
`ROCKY_FINGERPRINT` in `packages/Makefile`.

## Replace a key

Clients must trust the new key before anything is signed with it: add its
fingerprint (FreeBSD: a second file under `trusted/`) or public key (Rocky),
deploy to every client, then sign with the new key, then remove the old one.
