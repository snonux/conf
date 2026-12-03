# keybr

Self-hosted [keybr.com](https://github.com/aradzie/keybr.com) typing tutor,
`https://keybr.f3s.buetow.org` (LAN: `keybr.f3s.lan.buetow.org`). Namespace
`services`, ArgoCD app `keybr`. Volume `/data/nfs/k3svolumes/keybr/data`
(create once).

```sh
just status | logs [lines] | port-forward [3000] | sync | argocd-status | restart
```

## Image

Self-built from a pinned upstream commit, since upstream
(`aradzie/keybr.com`) has no tags, releases or image and `ryanrhymes/keybr`
only ever published a 2023 `:latest`. Current:
`registry.lan.buetow.org:30001/keybr:20260928-05a37bc-1` (commit
05a37bc5265f65ff538c59c613db29442f345d51 of 2026-09-28; node 26.14.0 trixie
build, trixie-slim runtime, both by digest). The runtime holds only the
webpack bundle and public assets (`root/`); SQLite is node's built-in
`node:sqlite`. Upstream's `initdb.ts` is deliberately not run: it creates a
demo login (`/login/xyz`).

Rebuild: bump `COMMIT`/`SHORT`/`DATE` (or `REVISION` for a base refresh) in
`docker-image/Justfile`, then

```sh
kubectl -n infra port-forward svc/docker-registry-service 35000:5000 &
cd docker-image && just f3s          # PORT=35000; build + push to the forward
```

and set the new tag in `helm-chart/templates/deployment.yaml`. Verify:
`curl --compressed https://keybr.f3s.buetow.org/` returns 200 and the
`/assets/*.js` it references load.

## Backing up progress

In anonymous mode progress lives in the browser's IndexedDB, not on the
server. Export it from the Profile page (Download), or from the browser
console:

```javascript
let request = indexedDB.open('history');
request.onsuccess = () => {
  let db = request.result;
  let tx = db.transaction('results', 'readonly');
  let getAll = tx.objectStore('results').getAll();
  getAll.onsuccess = () => {
    let blob = new Blob([JSON.stringify(getAll.result)], {type: 'application/json'});
    let a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = 'keybr-backup.json';
    a.click();
  };
};
```
