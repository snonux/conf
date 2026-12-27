# protonbridge

Headless Proton Mail Bridge (CLI) for aerc, namespace `services`, Argo CD app
`protonbridge`. IMAP/SMTP STARTTLS on Service ports 1143/1025 (NodePorts
30143/30025); the laptop reaches them through the `protonbridge-k3s-tunnel`
port-forward (see the `protonbridge` skill). State lives on the PV
`/data/nfs/k3svolumes/protonbridge/data`: vault (`dot-config/protonmail/bridge-v3`),
pass/gpg keychain holding the vault key (`.gnupg`, `.password-store`),
self-updates and the gluon IMAP cache (`dot-local`). Never delete it: a lost
vault or keychain means an interactive `login` (Proton password + 2FA).

## Image

Self-built from the pinned upstream source tag, since
`shenxn/protonmail-bridge` stopped publishing at 3.19.0-1. Current:
`registry.lan.buetow.org:30001/protonbridge:3.27.3-1` (tag v3.27.3, commit
4bc8b5de314532a03d5a02fedbed919adb8740eb, golang 1.26.9-trixie build,
debian trixie-slim runtime, both by digest). The install layout matches the old
image so the PV state carries over.

Rebuild: bump `VERSION`/`COMMIT` (or `REVISION` for a base-image refresh) in
`docker-image/Justfile`, then

```sh
kubectl -n infra port-forward svc/docker-registry-service 35000:5000 &
cd docker-image && just f3s          # PORT=35000; build + push to the forward
```

and set the new tag in both containers of `helm-chart/templates/deployment.yaml`.
Back up the PV state first (tar `.gnupg .password-store dot-config` from the
pod). Verify with the skill's TLS + IMAP/SMTP login checks; the pinned
certificate lives in the vault and must not change.

The Bridge still self-updates into `dot-local`; the launcher runs such an
update only when it is strictly newer than the image's own version.

## Rollback from 3.27.3

Stop the writer before restoring the matching vault and keychain backup
with the previous `3.27.2-1` image. Preserve subsequent changes first.
Check the pinned certificate and both mail protocols after recovery.

## Historical rollback from 3.27.2

The Argo CD Application (`f3s/argocd-apps/services/protonbridge.yaml`) is
applied with `kubectl apply` and only points at `helm-chart/` on master, so a
rollback is a git change; re-apply the Application only if that file changes
too. Back to the old `shenxn/protonmail-bridge:3.19.0-1` image:

```sh
# Only the chart: a plain git revert of c23f65e conflicts with later edits
# of this README and would also delete the build files.
git checkout c23f65e~1 -- f3s/protonbridge/helm-chart   # 3.19 image + apt-get libfido2
git commit -m 'protonbridge: back to shenxn 3.19.0-1'
python3 gonf/etchosts/check-offline.py && git push github HEAD:master
kubectl -n cicd annotate application protonbridge argocd.argoproj.io/refresh=normal --overwrite
```

This is safe only while the PV still holds the self-update
`dot-local/share/protonmail/bridge-v3/updates/3.27.2`: the 3.19 launcher runs that
newer binary, so the vault keeps being opened by 3.27.2. A bare 3.19 binary
must never open the vault last written by 3.27.2 (no downgrade path), so do
not delete that directory or pin the launcher to its bundled binary while on
the old image. If it is gone, roll forward instead. The pre-switch state is
on the PV in `backup-gs4-20261203/` (`state.tar`: vault, keychain, config;
`gluon.tar`: IMAP cache); a lost or unreadable vault means a fresh `login`.

After any Bridge pod change, restart the laptop tunnel
(`protonbridge-k3s-tunnel`, see the `protonbridge` skill): its port-forward
dies with the old pod. Then re-run the skill's TLS + IMAP/SMTP checks.
