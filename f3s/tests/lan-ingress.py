"""Check public/LAN ingress pairs on the current f3s cluster using kubectl and curl."""
import concurrent.futures
import json
import socket
import subprocess
import sys
from urllib.parse import urlsplit

VIP = "10.20.0.138"
PUBLIC = ".f3s.buetow.org"
LAN = ".f3s.lan.buetow.org"
PATHS = {
    "anki": "/health",
    "bgtutor-mcp": "/healthz",
    "immich": "/api/server/ping",
    "koreader": "/healthcheck",
    "pkgrepo": "/healthz",
    "player": "/api/v1/server-identity",
    "xplayer": "/api/v1/server-identity",
}


def routes():
    raw = subprocess.check_output(["kubectl", "get", "ingress", "-A", "-o", "json"])
    result = {}
    for ingress in json.loads(raw)["items"]:
        annotations = ingress["metadata"].get("annotations", {})
        owner = annotations.get("argocd.argoproj.io/tracking-id", "").split(":")[0]
        if not owner:
            continue
        for rule in ingress["spec"]["rules"]:
            host = rule.get("host", "")
            if not host.endswith((PUBLIC, LAN)):
                continue
            if host in result:
                raise ValueError(f"duplicate host {host}")
            result[host] = (owner, ingress, rule["http"]["paths"])
    return result


def request(name, local):
    host = name + (LAN if local else PUBLIC)
    port = 2443 if name == "code" and not local else 443
    url = f"https://{host}:{port}" + PATHS.get(name, "/")
    args = ["curl", "--silent", "--show-error", "--noproxy", "*", "--max-time", "15",
            "--output", "/dev/null", "--write-out", "%{http_code} %{remote_ip} %{redirect_url}"]
    if name == "koreader":
        args += ["--header", "Accept: application/vnd.koreader.v1+json"]
    expected = "401" if name in ("term", "webdav") else "200"
    for _ in range(5):
        status, ip, redirect = subprocess.check_output(args + [url], text=True).split(" ", 2)
        if local and ip != VIP:
            raise ValueError(f"{host} connected to {ip} instead of the VIP")
        if not redirect:
            if status != expected:
                raise ValueError(f"{host} returned HTTP {status}, expected {expected}")
            return status
        dest = urlsplit(redirect)
        if dest.hostname != host or dest.scheme != "https" or (dest.port or 443) != port:
            raise ValueError(f"{host} redirected outside its HTTPS origin")
        url = redirect
    raise ValueError(f"too many redirects on {host}")


def check(table, public):
    name = public[:-len(PUBLIC)]
    local = name + LAN
    owner, src, paths = table[public]
    lan_owner, dst, lan_paths = table[local]
    if (owner, src["metadata"]["namespace"], paths) != (
            lan_owner, dst["metadata"]["namespace"], lan_paths):
        raise ValueError("different Argo owner, namespace, paths or Service targets")
    spec = dst["spec"]
    annotations = dst["metadata"]["annotations"]
    prefix = "traefik.ingress.kubernetes.io/router."
    if spec.get("ingressClassName") != "traefik" or annotations.get(prefix + "entrypoints") != "websecure":
        raise ValueError("expected Traefik websecure")
    source_chain = src["metadata"]["annotations"].get(prefix + "middlewares", "")
    if source_chain and source_chain != annotations.get(prefix + "middlewares"):
        raise ValueError("different middleware chain")
    if not any(local in t["hosts"] and t.get("secretName") for t in spec.get("tls", [])):
        raise ValueError("missing TLS host or certificate reference")
    addresses = {info[4][0] for info in socket.getaddrinfo(local, 443, type=socket.SOCK_STREAM)}
    if addresses != {VIP}:
        raise ValueError(f"unexpected LAN addresses {addresses}")
    return owner, request(name, False), request(name, True)


def main():
    table = routes()
    public = sorted(host for host in table if host.endswith(PUBLIC))
    if not public:
        sys.exit("No Argo CD public ingresses found")
    owners = set()
    passed = 0
    with concurrent.futures.ThreadPoolExecutor(max_workers=4) as pool:
        results = {host: pool.submit(check, table, host) for host in public}
        for host, result in results.items():
            try:
                owner, external, internal = result.result()
            except (KeyError, OSError, ValueError, subprocess.CalledProcessError) as error:
                print(f"FAIL {host}: {error}")
                continue
            owners.add(owner)
            passed += 1
            print(f"OK {host} ({owner}) public {external} LAN {internal}")
    print(f"{passed}/{len(public)} host pairs passed across {len(owners)} applications")
    return int(passed != len(public))


if __name__ == "__main__":
    sys.exit(main())
