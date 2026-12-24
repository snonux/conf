# Package signing keys

The public halves live here. The private keys stay on earth, outside the
checkout; frontends, the package storage, build hosts and the nginx pod only
ever get public keys and signed files.

| Repository | Public key | Private key on earth | Backup in foostore (Password field) |
|---|---|---|---|
| FreeBSD, RSA-4096 | `freebsd-repo.pub` | `freebsd-repo.key` | `Infra/pkgrepo-freebsd-rsa.pem.b64` |
| Rocky, RSA-4096 OpenPGP | `rocky-rpm.pub` | `gnupg/`, export `rocky-rpm.sec.asc` | `Infra/pkgrepo-rocky-rpm.asc.b64` |
| NetBSD, RSA-4096 X.509 | `netbsd-pkg.pem` | `netbsd-pkg.key` | `Infra/pkgrepo-netbsd-pkg.pem.b64` (key, then certificate) |

Private files are in `~/.local/share/f3s-package-signing` (0700, files 0600).
They are not encrypted there: protect earth's account and disk. The backups
are base64 of the whole file. On 2026-12-24 all three were read back and matched.

OpenBSD packages are signed with signify on fishfinger, and the build stops
there if the key is missing. Clients already have its public key, so it is not
listed here; the vault has a copy as `Infra/pkgrepo-openbsd-signify.sec.b64`.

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

- **NetBSD**: every new package. pi0 assembles it, then
  `sign-netbsd-package.py` on earth compares each file with the local build and
  signs. pi0 and pi1 (gonf `pis_netbsd_pkg_repo_config`) check the whole file
  before installing it. The rule covers only our packages, because the official
  pkgsrc ones are unsigned. By hand:
  `pkg_add -C /etc/f3s-pkgrepo/pkg_install.conf URL`. `pkg_add` alone would
  notice tampering only after removing the installed version. Of the packages
  published before 2026-12-24 only dtail 4.3.2ng and f3sctl 0.12.0 are signed;
  sign an older one before a rollback. The certificate is valid until 2056.

Note that FreeBSD's `pkg update` exits 0 after it refused a signature: it prints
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
