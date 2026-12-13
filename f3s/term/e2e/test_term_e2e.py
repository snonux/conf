"""Unit tests for the DNS part of term_e2e.py (no network: _dig is faked)."""
import unittest

import term_e2e as T

BLOWFISH = ('23.88.35.144', '2a01:4f8:c17:20f1::42')
FISHFINGER = ('46.23.94.99', '2a03:6000:6f67:624::99')


def fake_dig(answers):
    """A _dig that answers from {(server, rdtype): [addresses]}.

    A missing server falls back to the entry for server None (everyone).
    """
    def dig(name, server, rdtype='A'):
        return answers.get((server, rdtype), answers.get((None, rdtype), []))
    return dig


def everyone(frontend):
    return {(None, 'A'): [frontend[0]], (None, 'AAAA'): [frontend[1]]}


class PublicDNS(unittest.TestCase):
    def setUp(self):
        self.real = T._dig
        self.addCleanup(lambda: setattr(T, '_dig', self.real))

    def test_either_frontend_may_be_active(self):
        # The active role alternates weekly (dns-failover.ksh).
        for frontend in (FISHFINGER, BLOWFISH):
            T._dig = fake_dig(everyone(frontend))
            self.assertEqual(T._resolve(T.PUBLIC_HOST, 'public'), frontend[0])

    def test_authorities_must_agree(self):
        answers = everyone(BLOWFISH)
        answers[('46.23.94.99', 'A')] = [FISHFINGER[0]]  # fishfinger still serves itself
        T._dig = fake_dig(answers)
        with self.assertRaisesRegex(T.CheckFailed, 'fishfinger'):
            T._resolve(T.PUBLIC_HOST, 'public')

    def test_an_address_that_is_no_frontend_fails(self):
        T._dig = fake_dig({(None, 'A'): ['192.0.2.1'], (None, 'AAAA'): [BLOWFISH[1]]})
        with self.assertRaisesRegex(T.CheckFailed, 'not a frontend'):
            T._resolve(T.PUBLIC_HOST, 'public')

    def test_resolver_with_the_other_frontends_aaaa_fails(self):
        answers = everyone(BLOWFISH)
        answers[('10.30.0.1', 'AAAA')] = [FISHFINGER[1]]  # stale after the weekly swap
        T._dig = fake_dig(answers)
        with self.assertRaisesRegex(T.CheckFailed, 'wifi unbound'):
            T._resolve(T.PUBLIC_HOST, 'public')

    def test_stale_stub_fails(self):
        answers = everyone(BLOWFISH)
        answers[(None, 'A')] = [FISHFINGER[0]]
        for server in ('23.88.35.144', '46.23.94.99', '10.30.0.1', '10.20.0.1'):
            answers[(server, 'A')] = [BLOWFISH[0]]
        T._dig = fake_dig(answers)
        with self.assertRaisesRegex(T.CheckFailed, 'local resolver'):
            T._resolve(T.PUBLIC_HOST, 'public')


if __name__ == '__main__':
    unittest.main()
