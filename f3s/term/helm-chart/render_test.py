"""Render checks for the term chart.

Templates are plain YAML (no Helm actions). They are loaded with PyYAML, not
rendered by Helm.
"""
import re
import unittest
from pathlib import Path

import yaml

CHART = Path(__file__).resolve().parent
TEMPLATES = CHART / 'templates'
IMAGE = (
    'registry.lan.buetow.org:30001/term:20261214-1'
    '@sha256:6b0e99474f109362875f3a436d0aec9ae4f642fc01f77a4013c54ae5bb1cc33b'
)
COPY = 'cp /run/secrets/lab-ssh/id_ed25519 /home/paul/.ssh/id_ed25519'
CHOWN_DIR = re.compile(r'chown\s+-R\s+1000:1000\s+/home/paul/\.ssh(?!/)')
CHMOD_DIR = re.compile(r'chmod\s+700\s+/home/paul/\.ssh(?!/)')
CHMOD_KEY = re.compile(r'chmod\s+600\s+/home/paul/\.ssh/id_ed25519\b')
CHOWN_SECRET = re.compile(r'chown\b[^\n]*/run/secrets')


def load_templates():
    docs = []
    for path in sorted(TEMPLATES.glob('*.yaml')):
        text = path.read_text()
        if '{{' in text or '{%' in text:
            raise AssertionError('%s is not plain YAML' % path.name)
        for doc in yaml.safe_load_all(text):
            if doc:
                docs.append(doc)
    return docs


def command_text(container):
    return ' '.join(str(part) for part in (container.get('command') or []))


class TermChart(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.docs = load_templates()
        deploys = [
            d for d in cls.docs
            if d.get('kind') == 'Deployment' and d['metadata']['name'] == 'term'
        ]
        if len(deploys) != 1:
            raise AssertionError('expected one term Deployment, found %d' % len(deploys))
        cls.deploy = deploys[0]
        cls.pod = cls.deploy['spec']['template']['spec']
        terms = [c for c in cls.pod.get('containers') or [] if c.get('name') == 'term']
        if len(terms) != 1:
            raise AssertionError('expected one term container, found %d' % len(terms))
        cls.term = terms[0]

    def test_deployment_shape(self):
        spec = self.deploy['spec']
        self.assertEqual(spec['replicas'], 1)
        self.assertEqual(spec['strategy']['type'], 'Recreate')
        self.assertIs(self.pod['automountServiceAccountToken'], False)
        self.assertIs(self.pod['hostNetwork'], False)
        resources = self.term['resources']
        self.assertEqual(resources['requests']['memory'], '1Gi')
        self.assertEqual(str(resources['requests']['cpu']), '1')
        self.assertEqual(resources['limits']['memory'], '2Gi')
        self.assertEqual(str(resources['limits']['cpu']), '4')
        self.assertEqual(self.term['image'], IMAGE)
        self.assertNotIn('command', self.term)

    def test_ingress_public_and_lan(self):
        ingresses = [d for d in self.docs if d.get('kind') == 'Ingress']
        by_name = {d['metadata']['name']: d for d in ingresses}
        self.assertEqual(set(by_name), {'term-ingress', 'term-ingress-lan'})

        public = by_name['term-ingress']
        self.assertEqual(
            public['metadata']['annotations'][
                'traefik.ingress.kubernetes.io/router.entrypoints'
            ],
            'web',
        )
        self.assertEqual(
            [rule.get('host') for rule in public['spec'].get('rules') or []],
            ['term.f3s.buetow.org'],
        )
        self.assertNotIn('tls', public['spec'])

        lan = by_name['term-ingress-lan']
        self.assertEqual(
            lan['metadata']['annotations'][
                'traefik.ingress.kubernetes.io/router.entrypoints'
            ],
            'websecure',
        )
        tls_secrets = [
            tls.get('secretName') for tls in lan['spec'].get('tls') or []
        ]
        lan_hosts = []
        for tls in lan['spec'].get('tls') or []:
            lan_hosts.extend(tls.get('hosts') or [])
        for rule in lan['spec'].get('rules') or []:
            lan_hosts.append(rule.get('host'))
        self.assertEqual(set(lan_hosts), {'term.f3s.lan.buetow.org'})
        self.assertEqual(tls_secrets, ['f3s-lan-tls'])

        for ing in (public, lan):
            middleware = ing['metadata']['annotations'][
                'traefik.ingress.kubernetes.io/router.middlewares'
            ]
            # Authentication first, then compression of the page.
            self.assertEqual(
                middleware,
                'services-term-basic-auth@kubernetescrd,'
                'services-term-compress@kubernetescrd',
            )
        compress = [
            d for d in self.docs
            if d.get('kind') == 'Middleware' and d['metadata']['name'] == 'term-compress'
        ]
        self.assertEqual(len(compress), 1)
        self.assertEqual(compress[0]['spec'], {'compress': {}})

    def test_init_copies_lab_key(self):
        inits = self.pod.get('initContainers') or []
        scripts = [(c.get('name'), command_text(c)) for c in inits]
        matched = [c for c in inits if COPY in command_text(c)]
        self.assertTrue(matched, 'no init container copies the lab key; have %s' % scripts)
        init = matched[0]
        script = command_text(init)
        self.assertEqual(init['securityContext']['runAsUser'], 0)
        self.assertRegex(script, CHOWN_DIR)
        self.assertRegex(script, CHMOD_DIR)
        self.assertRegex(script, CHMOD_KEY)
        # A secret mount is read-only. Chowning it leaves the pod in Init:Error.
        self.assertNotRegex(script, CHOWN_SECRET)
        secret_volumes = self._lab_secret_volumes()
        self.assertEqual(len(secret_volumes), 1)
        mounts = [
            m for m in init.get('volumeMounts') or []
            if m['name'] == secret_volumes[0]
        ]
        self.assertEqual(len(mounts), 1)
        self.assertEqual(mounts[0]['mountPath'], '/run/secrets/lab-ssh')
        self.assertIs(mounts[0].get('readOnly'), True)
        self.assertNotIn('subPath', mounts[0])
        empties = [
            m for m in init.get('volumeMounts') or []
            if m.get('mountPath') == '/home/paul/.ssh'
        ]
        self.assertEqual(len(empties), 1)
        self.assertFalse(empties[0].get('readOnly', False))
        vol = next(v for v in self.pod['volumes'] if v['name'] == empties[0]['name'])
        self.assertIn('emptyDir', vol)

    def test_no_secret_object(self):
        secrets = [
            d['metadata'].get('name') for d in self.docs if d.get('kind') == 'Secret'
        ]
        self.assertEqual(secrets, [])

    def test_no_subpath_or_file_mount(self):
        containers = list(self.pod.get('containers') or [])
        containers.extend(self.pod.get('initContainers') or [])
        for container in containers:
            for mount in container.get('volumeMounts') or []:
                self.assertNotEqual(
                    mount.get('subPath'), 'id_ed25519', container.get('name'),
                )
                self.assertNotEqual(
                    mount.get('mountPath'),
                    '/home/paul/.ssh/id_ed25519',
                    container.get('name'),
                )

    def test_term_lab_secret_not_mounted(self):
        secret_volumes = set(self._lab_secret_volumes())
        self.assertEqual(len(secret_volumes), 1)
        keys = []
        for vol in self.pod['volumes']:
            secret = vol.get('secret') or {}
            if secret.get('secretName') == 'term-lab-ssh':
                keys = [item.get('key') for item in secret.get('items') or []]
        self.assertIn('id_ed25519', keys)
        mounted = {m['name'] for m in self.term.get('volumeMounts') or []}
        self.assertFalse(
            secret_volumes & mounted,
            'term container mounts the lab SSH secret',
        )

    def test_term_sudo_stays_unprivileged(self):
        # sudo is setuid. Denying escalation makes `sudo -n` fail. The
        # container still must not be privileged or reach the host.
        ctx = self.term.get('securityContext') or {}
        self.assertIsNot(ctx.get('privileged'), True)
        self.assertIsNot(ctx.get('allowPrivilegeEscalation'), False)
        caps = ctx.get('capabilities') or {}
        self.assertFalse(caps.get('add'))
        self.assertIsNot(self.pod.get('hostNetwork'), True)
        for vol in self.pod.get('volumes') or []:
            self.assertNotIn('hostPath', vol)

    def test_protonbridge_relay_and_password_mount(self):
        relays = [
            c for c in self.pod.get('containers') or []
            if c.get('name') == 'protonbridge-relay'
        ]
        self.assertEqual(len(relays), 1)
        relay = relays[0]
        # Same pin as the term container: socat is in that image.
        self.assertEqual(relay['image'], self.term['image'])
        text = command_text(relay)
        self.assertIn('bind=127.0.0.1', text)
        self.assertIn('protonbridge.services.svc.cluster.local:1143', text)
        self.assertIn('protonbridge.services.svc.cluster.local:1025', text)
        self.assertNotIn('insecure', text)
        relay_mounts = relay.get('volumeMounts') or []
        self.assertEqual(relay_mounts, [])
        mounts = [
            m for m in self.term.get('volumeMounts') or []
            if m.get('mountPath') == '/run/secrets/protonbridge'
        ]
        self.assertEqual(len(mounts), 1)
        self.assertIs(mounts[0].get('readOnly'), True)
        vol = next(v for v in self.pod['volumes'] if v['name'] == mounts[0]['name'])
        secret = vol['secret']
        self.assertEqual(secret['secretName'], 'term-protonbridge')
        self.assertEqual(secret['defaultMode'], 0o444)
        self.assertEqual(secret['items'][0]['key'], 'password')
        self.assertEqual(secret['items'][0]['path'], 'password')

    def test_term_writable_emptydir(self):
        mounts = [
            m for m in self.term.get('volumeMounts') or []
            if m.get('mountPath') == '/home/paul/.ssh'
        ]
        self.assertEqual(len(mounts), 1, self.term.get('volumeMounts'))
        self.assertFalse(mounts[0].get('readOnly', False))
        vol = next(v for v in self.pod['volumes'] if v['name'] == mounts[0]['name'])
        self.assertIn('emptyDir', vol)

    def test_persistent_home(self):
        # Static hostPath PV on NFS plus a PVC, like the other f3s charts.
        pvs = [d for d in self.docs if d.get('kind') == 'PersistentVolume']
        self.assertEqual(len(pvs), 1)
        pv = pvs[0]['spec']
        self.assertEqual(pv['hostPath'],
                         {'path': '/data/nfs/k3svolumes/term/home', 'type': 'Directory'})
        self.assertEqual(pv['persistentVolumeReclaimPolicy'], 'Retain')
        pvc = next(d for d in self.docs if d.get('kind') == 'PersistentVolumeClaim')
        self.assertEqual(pvc['metadata']['name'], 'term-home-pvc')
        self.assertEqual(pvc['spec']['storageClassName'], '')
        vol = next(v for v in self.pod['volumes'] if v['name'] == 'home')
        self.assertEqual(vol['persistentVolumeClaim']['claimName'], 'term-home-pvc')
        paths = [m['mountPath'] for m in self.term['volumeMounts']]
        # The home is mounted before the .ssh emptyDir that sits inside it.
        self.assertLess(paths.index('/home/paul'), paths.index('/home/paul/.ssh'))
        probe = self.term['livenessProbe']['exec']['command']
        self.assertEqual(probe, ['test', '-f', '/home/paul/.nfs-sentinel'])

    def test_nfs_sentinel_init_first(self):
        inits = self.pod['initContainers']
        self.assertEqual(inits[0]['name'], 'nfs-check-home')
        self.assertEqual(inits[0]['image'], 'busybox:1.36.1')
        self.assertIn('/mnt/.nfs-sentinel', command_text(inits[0]))
        mount = inits[0]['volumeMounts'][0]
        self.assertEqual((mount['name'], mount['mountPath'], mount['readOnly']),
                         ('home', '/mnt', True))

    def _lab_secret_volumes(self):
        return [
            vol['name'] for vol in self.pod['volumes']
            if (vol.get('secret') or {}).get('secretName') == 'term-lab-ssh'
        ]


if __name__ == '__main__':
    unittest.main()
