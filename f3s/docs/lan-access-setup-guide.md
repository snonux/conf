# LAN access to f3s services

`https://<service>.f3s.lan.buetow.org` reaches k3s directly from the LAN,
bypassing the OpenBSD relayd and WireGuard path used for
`<service>.f3s.buetow.org`.

```
external: Internet -> OpenBSD relayd -> WireGuard -> Traefik (k3s)
LAN:      client -> CARP VIP 10.20.0.138 (f0/f1 relayd, TCP) -> Traefik :443 on r0/r1/r2
```

| Piece | Where |
|---|---|
| DNS | Pi-hole on pi2/pi3 answers `*.f3s.lan.buetow.org` with 10.20.0.138 ([`../pihole/README.md`](../pihole/README.md)) |
| CARP VIP | 10.20.0.138, vhid 1 (the old 192.168.1.138 was retired in task i24); f0 (10.20.0.130) master advskew 0, f1 (.131) backup advskew 100; also carries stunnel NFS on 2323 |
| relayd | f0 and f1, `/usr/local/etc/relayd.conf` (from `f3s/freebsd-hosts/relayd/relayd.conf`), `relayd_enable=YES` |
| backend | `table <k3s_nodes> { 10.20.0.120 10.20.0.121 10.20.0.122 }`, `forward to <k3s_nodes> port 443 check tcp`, no `tls` keyword |
| TLS | Traefik, secret `f3s-lan-tls` from cert-manager ([`../cert-manager/README.md`](../cert-manager/README.md)) |
| client trust | `just export-ca` in `f3s/cert-manager`, install the CA |

## Add a service

Every Argo CD ingress hostname `X.f3s.buetow.org` needs a matching
`X.f3s.lan.buetow.org`. Use the same namespace, paths, services, ports and
access controls, including middleware. Keep aliases that clients already
use. Check new namespaces for a local certificate and add SANs for nested
hosts. A wildcard covers only one DNS label. Publish through the owning
chart and Argo CD.

Clients on the lab network or authorised WireGuard routes reach the shared
VIP. Home Wi-Fi alone does not grant access. Never pin clients to an r-node.
CARP protects the relay address. The relays check TCP port 443 on each
r-node and Traefik runs three replicas spread across the nodes. If a node
drops, new connections can reach the others once relayd detects the failure.
An active stream may need to reconnect. The app still needs a ready endpoint.

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: <app>-ingress-lan
  namespace: services
  annotations:
    traefik.ingress.kubernetes.io/router.entrypoints: websecure
spec:
  ingressClassName: traefik
  tls:
    - hosts: [<app>.f3s.lan.buetow.org]
      secretName: f3s-lan-tls
  rules:
    - host: <app>.f3s.lan.buetow.org
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: <app>-service
                port:
                  number: <port>
```

This is `navidrome/helm-chart/templates/ingress.yaml`'s LAN ingress.

## Check and debug

```sh
doas sockstat -4 -l | grep 10.20.0.138        # on f0/f1: relayd :80/:443, stunnel :2323
ifconfig vm-public | grep carp                      # MASTER/BACKUP
doas relayctl show hosts                      # backend health
doas relayd -n                                # config check
doas grep relayd /var/log/daemon.log | tail -50
curl --resolve navidrome.f3s.lan.buetow.org:443:10.20.0.120 https://navidrome.f3s.lan.buetow.org/    # from the lab with CA trust
kubectl get pods -n kube-system -l app.kubernetes.io/name=traefik
kubectl get ingress -n services | grep lan
```

| Symptom | Look at |
|---|---|
| name doesn't resolve | Pi-hole wildcard on pi2/pi3 |
| connection refused | relayd running on the CARP master, `ifconfig vm-public | grep carp` |
| 502 / timeout | k3s nodes reachable from f0/f1, Traefik pods, `relayctl show hosts` |
| 404 | the `*-ingress-lan` object exists and points at the right service |
| cert warning | CA not trusted, or stale `f3s-lan-tls` in that namespace |

After changing relayd TLS settings: `doas service relayd restart` on f0
and f1, never `reload`.

From the conf repository root on a client with CA trust, kubectl access
and the lab route, run `python3 f3s/tests/lan-ingress.py`. It checks live
Argo CD ingress pairs, service routing, DNS, TLS, redirects and expected
HTTP responses. For a failover exercise, first confirm three ready
Traefik endpoints on distinct nodes. Withdraw one HTTPS target temporarily
from the active relay, retest the VIP, restore the target and confirm all
three are up. The CARP address also serves NFS. Leave host interfaces up.
