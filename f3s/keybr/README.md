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
`registry.lan.buetow.org:30001/keybr:20260928-05a37bc-2` (commit
05a37bc5265f65ff538c59c613db29442f345d51 of 2026-09-28; node 26.14.0 trixie
build, trixie-slim runtime, both by digest). The runtime holds only the
webpack bundle and public assets (`root/`); SQLite is node's built-in
`node:sqlite` (`/data/database.sqlite` on the PV).

Upstream's `initdb.ts` is deliberately not run: it creates a demo login
(`/login/xyz`). Its schema half is: `docker-image/initschema.ts` runs
`createSchema` alone (creates only missing tables, so every start is safe)
before the server, which is why `/_/high-scores` works. `tini -g` is PID 1,
so a pod delete ends in about a second instead of the 30 s grace period.

Email login (`/login/*`, `/auth/*`) answers 500 "Missing env property
'MAIL_DOMAIN'" on purpose: the mailer needs `MAIL_DOMAIN` and `MAIL_KEY`, and
dummy values would make the login form post visitors' addresses to
api.mailgun.net. The tutor itself runs in anonymous mode and needs neither.

Rebuild: bump `COMMIT`/`SHORT`/`DATE` (or `REVISION` for a rebuild of the
same commit) in `docker-image/Justfile`, then

```sh
kubectl -n infra port-forward svc/docker-registry-service 35001:5000 &
cd docker-image && just f3s          # PORT=35001; build + push to the forward
```

and set the new tag in `helm-chart/templates/deployment.yaml`. Verify:
`curl --compressed https://keybr.f3s.buetow.org/` returns 200 and the
`/assets/*.js` it references load, and `/_/high-scores` returns 200 JSON.

## Rollback

Argo CD syncs the chart from git, so a rollback is a commit: set `image:` in
`helm-chart/templates/deployment.yaml` to the previous good reference, commit,
push, then `just sync` (the Deployment is `Recreate`, so the old pod stops
first). Keep `appVersion` in `Chart.yaml` in step. Previous references:

- `registry.lan.buetow.org:30001/keybr:20260928-05a37bc-1`: same commit
  without the schema init and tini (slow pod stop; on a fresh PV its DB
  endpoints return 500, here the tables already exist).
- `ryanrhymes/keybr:latest@sha256:e3dc485a623cb04097ed5bf1ea3b7718a8b79459c6b8bcb159abbd70a4362298`:
  the 2023 community image before the self-build (entrypoint `node
  root/index.js`: no demo login, but also no schema init and no tini).

The schema the init created stays in `/data/database.sqlite`; older images
ignore or reuse it, so no data step is needed. `git revert <commit>` of the
bump works the same way.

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
