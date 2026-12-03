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
`registry.lan.buetow.org:30001/protonbridge:3.27.2-1` (tag v3.27.2, commit
3e9f85aa3c676a573b64b1d90829970ded26dbfa; golang 1.26.9-trixie build,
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
