"""Tests for verify.py with a simulated node: python3 -m unittest docs/test_verify.py"""
import hashlib
import importlib.util
import os
import types
import unittest

spec = importlib.util.spec_from_file_location("verify", os.path.join(os.path.dirname(__file__), "verify.py"))
verify = importlib.util.module_from_spec(spec)
spec.loader.exec_module(verify)

ATT = "11" * 32 + "22" * 64
TEXT = b"We will keep the night ferry running all winter."


def line(window, status=1, text_hash=hashlib.sha256(TEXT).hexdigest()):
    return f"{window} {status} 1 {text_hash} 0 {ATT}"


FULL = "\n".join(line(300 * (i + 1)) for i in range(verify.PAGE))


class ReadReceipts(unittest.TestCase):
    def test_reads_every_page(self):
        pages = {0: FULL, 300 * verify.PAGE: line(300 * (verify.PAGE + 1))}
        self.assertEqual(len(verify.read_receipts(lambda after: pages[after])), verify.PAGE + 1)

    def test_fails_when_the_node_repeats_a_page(self):
        with self.assertRaises(SystemExit):
            verify.read_receipts(lambda after: FULL)

    def test_fails_when_windows_go_back(self):
        with self.assertRaises(SystemExit):
            verify.read_receipts(lambda after: line(600) + "\n" + line(300))


class Check(unittest.TestCase):
    def setUp(self):
        self.ok = verify.ed25519_ok
        verify.ed25519_ok = lambda *a: True
        self.args = types.SimpleNamespace(chain_id="dev", realm="gno.land/r/stele", capture=42, k=1, openssl="openssl")

    def tearDown(self):
        verify.ed25519_ok = self.ok

    def run_check(self, r, text_of):
        return verify.check(self.args, verify.parse(r), text_of)

    def test_text_unavailable_is_not_verified(self):
        self.assertEqual(self.run_check(line(300), lambda r: (None, "IPFS: down")), verify.NO_TEXT)

    def test_later_receipts_are_still_checked(self):
        texts = iter([(None, "IPFS: down"), (TEXT, "")])
        got = [self.run_check(line(w), lambda r: next(texts)) for w in (300, 600)]
        self.assertEqual(got, [verify.NO_TEXT, verify.VERIFIED])

    def test_tampered_text_fails(self):
        self.assertEqual(self.run_check(line(300), lambda r: (b"tampered", "")), verify.FAILED)

    def test_bad_signatures_fail_even_without_text(self):
        verify.ed25519_ok = lambda *a: False
        self.assertEqual(self.run_check(line(300), lambda r: (None, "IPFS: down")), verify.FAILED)


if __name__ == "__main__":
    unittest.main()
