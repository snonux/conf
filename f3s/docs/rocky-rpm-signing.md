# Signed Rocky RPM repository

Live since 2026-12-24 on r0, r1, r2 and pi3. Keys and backups:
[packages/keys](../../packages/keys/README.md). Needs `rpm-sign` and
`createrepo_c` on earth.

## Publish

```sh
make -C packages dtail-rocky-prepare    # build, sign, check; publishes nothing
make -C packages dtail-rocky-publish    # check again, upload, switch over
```

`make dtail-rocky` does both. The aarch64 RPM is built on pi2, which gets no
key. Signing happens on earth after both RPMs are back: RPMs first, then
`createrepo_c`, then `repomd.xml.asc`. The check trusts only the committed
public key and also compares every metadata file with its checksum.

`publish-rocky-repo.sh` keeps the replaced tree as `rockylinux/9.previous` and
stops when one is already there: remove it once the current tree is proven.
If the switch is interrupted it puts the old tree back; after a power loss
check for a leftover `9.publish-lock`.

## Clients

`rocky_pkg_repo_config` installs the public key, imports it into the RPM
database and writes `f3s-dtail.repo` with `gpgcheck=1` and `repo_gpgcheck=1`.
`gpgkey` is that local file, so the repository cannot offer its own key.
dnf keeps a second keyring for metadata; fill it once per host:

```sh
dnf -y --refresh --disablerepo='*' --enablerepo=f3s-dtail makecache
```

## When a signature check fails

Keep the checks on and do not import a key from the repository. Fix and sign
the tree again, or disable only `f3s-dtail` until then. Roll back only to a
signed tree: the `9.previous` left by the first signed publication
(2026-12-24) is unsigned, and clients refuse it.

## Test

`packages/scripts/test-rocky-signing.py` tests signing, checking, publishing
and a real dnf client with throwaway keys. Copy it, the four `*rocky*.sh`
scripts, `verify-rocky-metadata.py` and `gonf/rocky/assets/f3s-dtail.repo` into
one directory, mount only that into a Rocky 9 container with `rpm-build
rpm-sign createrepo_c gnupg2 python3`, and run it as root. All checks passed
on 2026-12-24.
