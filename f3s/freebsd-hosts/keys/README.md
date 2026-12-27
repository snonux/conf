# f3s FreeBSD USB ZFS Keys

The f-hosts keep ZFS raw encryption keys on a UFS USB stick mounted at `/keys`.
Do not mount that stick from `/etc/fstab`: a missing or corrupt USB stick must
not block the FreeBSD base OS from booting.

## Installed Files

- `/usr/local/sbin/f3s-mount-keys` mounts the USB key stick on demand.
- `/usr/local/sbin/f3s-load-zfs-keys` is a manual recovery helper that mounts
  `/keys`, then loads datasets from `zfskeys_datasets`.
- `/etc/rc.d/f3skeys` runs before FreeBSD's built-in `zfskeys` service.

The rc service deliberately returns success if the USB stick is missing or
fails `fsck_ufs -p`. Boot continues; encrypted datasets remain locked until the
stick is repaired and keys are loaded manually.

## Host Configuration

gonf installs the three scripts (0555 root:wheel) and owns the rc.conf keys
`f3skeys_enable`, `zfskeys_enable` and `zfskeys_datasets` on every f-host
(`gonf/freebsd/zfskeys.go`, tasks `freebsd_zfskeys_*`):

```sh
./gonf.sh -n cluster freebsd-hosts freebsd_zfskeys_scripts freebsd_zfskeys_rc_conf
./gonf.sh cluster freebsd-hosts freebsd_zfskeys_scripts freebsd_zfskeys_rc_conf
```

gonf never runs `f3skeys` or the helpers; `sh -n` every script before
committing a change, since a broken `f3skeys` leaves the datasets locked at
the next boot. Edit the repo copy, never the host copy.

Comment out any `/keys` line in `/etc/fstab`, for example:

```fstab
# /dev/da0 /keys ufs rw 0 2
```

If possible, label the UFS filesystem `F3S_KEYS` and let the script mount
`/dev/ufs/F3S_KEYS`. The script still falls back to `/dev/da0` for the current
single-stick host layout.

Current boot key-load datasets (per-host `KeyDatasets` in
`gonf/cluster/cluster.go`; the `sysrc` form is what gonf writes):

```sh
# f0
doas sysrc zfskeys_datasets="zdata/enc zdata/enc/nfsdata zroot/bhyve zroot/garage"

# f1
doas sysrc zfskeys_datasets="zdata/enc zroot/bhyve zroot/garage zdata/sink/f0/zdata/enc/nfsdata"

# f2 (removed from the cluster on 2026-12-25 due to a hardware defect;
# its Garage dataset is on f3 now)
doas sysrc zfskeys_datasets="zdata/enc zroot/bhyve zroot/garage zdata/sink/f3/zroot/bhyve/freebsd zdata/sink/f3/zroot/bhyve/rocky"

# f3
doas sysrc zfskeys_datasets="zroot/bhyve zroot/garage"
```

Replicated encrypted sinks use file keylocations so boot can load them without
a prompt (gonf task `freebsd_zfskeys_sink_key_location`):

```sh
# f1
doas zfs set keylocation=file:///keys/f0.lan.buetow.org:zdata.key \
  zdata/sink/f0/zdata/enc/nfsdata

# f2
doas zfs set keylocation=file:///keys/f3.lan.buetow.org:bhyve.key \
  zdata/sink/f3/zroot/bhyve/freebsd
doas zfs set keylocation=file:///keys/f3.lan.buetow.org:bhyve.key \
  zdata/sink/f3/zroot/bhyve/rocky
```

## Verification

```sh
doas service f3skeys start
mount | grep ' /keys '
doas service zfskeys status
doas /usr/local/sbin/f3s-load-zfs-keys
rcorder /etc/rc.d/* /usr/local/etc/rc.d/* | grep -E 'f3skeys|zfskeys|zfs$'
```

After a reboot, verify:

```sh
mount | grep ' /keys '
sysrc -n f3skeys_enable
sysrc -n zfskeys_enable
sysrc -n zfskeys_datasets
zfs list -H -o name,encryption,keylocation,keystatus,mounted |
  awk '$2 != "off" { print }'
```

Both VM backups below `zdata/sink/f3/zroot/bhyve` on f2 have `mountpoint=none`;
their keys should be available after boot, but the datasets are not expected
to be mounted. The sink moved from `zroot` to `zdata` on 2026-10-17.
