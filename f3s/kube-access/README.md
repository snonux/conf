# Laptop Kubernetes API over wg2

Earth's default kubeconfig now uses `https://127.0.0.1:16443` with
`tls-server-name: r0.wg0.wan.buetow.org`, retaining the existing CA and client
credentials. `wg0` remains available; `lan` preserves the original direct
LAN endpoint. Context `wg2` is an explicit alias for the default connection.
No kubeconfig or credentials belong in Git.

The user service `f3s-kube-wg2.service` binds only loopback and forwards via
SSH from the laptop's wg2 address (earth 10.99.0.2, zen below) to root@10.20.0.120:22, then r0's local6443.
Existing trusted host alias r0 and SSH identity/agent are used. This requires
wg-quick@wg2.service to be running and the existing SSH key to be available;
failed connections retry every10seconds. Enabled user-service startup is
not a tested reboot guarantee; an encrypted SSH identity may need unlocking
at login. No router API port or public listener is opened.

Install the non-secret unit when rebuilding the laptop:

```sh
install -m644 f3s/kube-access/f3s-kube-wg2.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now f3s-kube-wg2.service
kubectl get nodes
```

The kubeconfig edit is local and requires the existing credential-bearing
config. Preserve the original config privately before editing. Set only the
default cluster's server and TLS server name as above; keep CA/client auth,
namespace and alternative contexts. Never use insecure-skip-tls-verify.

Control:

```sh
systemctl --user status f3s-kube-wg2.service
systemctl --user restart f3s-kube-wg2.service
kubectl config use-context default
```

## zen (second laptop, 2026-12-06)

zen uses the same unit with `~/.config/f3s-kube-wg2.env`
(`WG2_ADDR=10.99.0.4`, `KUBE_TUNNEL_KEY=~/.ssh/f3s-kube-tunnel` as an
absolute path). Its differences from earth, on purpose:

- **SSH:** a dedicated ed25519 key, generated on zen. r0-r2 admit it through
  the gonf-managed `/etc/ssh/authorized_keys.d/root` (source
  `f3s/r-nodes/base/authorized_keys.root`, task `rnodes_base_sshd`) with
  `from="10.99.0.4",restrict,port-forwarding,permitopen="127.0.0.1:6443"` and
  a forced `/bin/false`: no shell, no other forward, only from zen's wg2
  address. Root's hand-kept `.ssh/authorized_keys` is unchanged.
- **Kubernetes identity:** its own client certificate, user `zen` (EC key
  generated on zen in `~/.kube/zen.key`, signed through a CSR with signer
  `kubernetes.io/kube-apiserver-client`, valid to 2027-12-06), bound to
  cluster-admin by `zen-cluster-admin.yaml` (`kubectl apply -f`). Revoke zen
  alone by deleting that binding. Renew before expiry: new CSR from zen's key
  (`openssl req -new -key ~/.kube/zen.key -subj /CN=zen`), approve, replace the
  embedded certificate.
- **kubectl:** upstream v1.37.3 in `/usr/local/bin` (checksum verified):
  Fedora 45 ships at most 1.35, outside the one-minor skew to the 1.37 server.

Verified 2026-12-06 from zen: `kubectl auth whoami` = zen, three nodes Ready,
listener on 127.0.0.1:16443 only; the key gave no shell and no forward to
127.0.0.1:22. earth's tunnel kept working on the generalized unit.

Verified on2026-11-08: real default kubectl TLS/authenticated node/pod queries,
all3nodes Ready, listener127.0.0.1 only, wg2 route/source99.2. First immediate
query raced SSH startup; listener then appeared and subsequent queries passed.
Private receipt/backup: ~/.local/state/conf/kube-wg2-20261108/.
