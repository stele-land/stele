#!/usr/bin/env python3
"""Check Stele receipts without trusting Stele: python3 docs/verify.py --help

Needs only Python 3 and OpenSSL 3 or later (for Ed25519). See docs/VERIFY.md.
"""
import argparse
import base64
import hashlib
import json
import os
import re
import struct
import subprocess
import sys
import tempfile
import urllib.request

ED25519_DER_PREFIX = bytes.fromhex("302a300506032b6570032100")
CID_PREFIX = bytes([0x01, 0x55, 0x12, 0x20])


def qeval(rpc, realm, expr):
    data = base64.b64encode(f"{realm}.{expr}".encode()).decode()
    body = json.dumps({"jsonrpc": "2.0", "id": 1, "method": "abci_query",
                       "params": {"path": "vm/qeval", "data": data}}).encode()
    req = urllib.request.Request(rpc, body, {"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=60) as r:
        res = json.load(r)["result"]["response"]["ResponseBase"]
    if res.get("Error"):
        raise SystemExit(f"{expr}: {res['Error'].get('value', res['Error'])}")
    out = base64.b64decode(res["Data"]).decode()
    m = re.fullmatch(r'\((".*") string\)\s*', out, re.S)
    if not m:
        raise SystemExit(f"{expr}: not a string result: {out[:80]}")
    return go_unquote(m.group(1))


def go_unquote(q):
    """Undo Go's strconv.Quote, which gno uses to print strings."""
    simple = {"a": 7, "b": 8, "f": 12, "n": 10, "r": 13, "t": 9, "v": 11, "\\": 92, '"': 34}
    out, i, s = bytearray(), 1, q
    while i < len(s) - 1:
        c = s[i]
        if c != "\\":
            out += c.encode()
            i += 1
            continue
        e = s[i + 1]
        if e in simple:
            out.append(simple[e])
            i += 2
        elif e == "x":
            out.append(int(s[i + 2:i + 4], 16))
            i += 4
        elif e in "uU":
            n = 4 if e == "u" else 8
            out += chr(int(s[i + 2:i + 2 + n], 16)).encode()
            i += 2 + n
        else:
            raise ValueError(f"unknown escape \\{e}")
    return out.decode()


def lp(s):
    b = s.encode()
    return struct.pack(">H", len(b)) + b


def message(chain_id, realm, capture, window, status, norm, text_hash):
    return (b"stele/v2" + lp(chain_id) + lp(realm) + struct.pack(">Q", capture)
            + struct.pack(">q", window) + bytes([status]) + lp(norm) + text_hash)


def ed25519_ok(openssl, pubkey, digest, sig):
    with tempfile.TemporaryDirectory() as d:
        paths = {n: os.path.join(d, n) for n in ("pub.der", "digest", "sig")}
        for n, b in (("pub.der", ED25519_DER_PREFIX + pubkey), ("digest", digest), ("sig", sig)):
            with open(paths[n], "wb") as f:
                f.write(b)
        r = subprocess.run([openssl, "pkeyutl", "-verify", "-pubin", "-keyform", "DER",
                            "-inkey", paths["pub.der"], "-rawin", "-in", paths["digest"],
                            "-sigfile", paths["sig"]], capture_output=True)
        return r.returncode == 0


def cid(text_hash):
    return "b" + base64.b32encode(CID_PREFIX + text_hash).decode().lower().rstrip("=")


def parse(line):
    f = line.split(" ")
    if len(f) != 6:
        raise SystemExit(f"bad receipt line: {line[:80]}")
    att = bytes.fromhex(f[5])
    if not att or len(att) % 96:
        raise SystemExit("bad attestations")
    return {"window": int(f[0]), "status": int(f[1]), "norm": f[2],
            "hash": bytes.fromhex(f[3]), "on_chain": f[4] == "1",
            "att": [(att[i:i + 32], att[i + 32:i + 96]) for i in range(0, len(att), 96)]}


def check(a, r, text_of):
    msg = message(a.chain_id, a.realm, a.capture, r["window"], r["status"], r["norm"], r["hash"])
    digest = hashlib.sha256(msg).digest()
    signers = {pk for pk, sig in r["att"] if ed25519_ok(a.openssl, pk, digest, sig)}
    ok = len(signers) == len(r["att"]) and len(signers) >= a.k
    print(f"window {r['window']} status {r['status']}: {len(signers)}/{len(r['att'])} valid signatures, quorum {a.k}: {'ok' if ok else 'FAILED'}")
    for pk, _ in r["att"]:
        print(f"  witness {pk.hex()}")
    if r["status"] == 1:
        text = text_of(r)
        good = hashlib.sha256(text).digest() == r["hash"]
        ok = ok and good
        print(f"  text: {len(text)} bytes, hash {'ok' if good else 'MISMATCH'}")
    return ok


def main():
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    p.add_argument("--rpc", default="https://rpc.onyx.testnets.gno.land:443")
    p.add_argument("--chain-id", default="onyx-1")
    p.add_argument("--realm", required=True, help="deployed realm path, as signed")
    p.add_argument("--capture", type=int, required=True)
    p.add_argument("--k", type=int, default=3, help="quorum (contract: 3)")
    p.add_argument("--gateway", default="https://gateway.pinata.cloud")
    p.add_argument("--openssl", default="openssl", help="OpenSSL 3 or later")
    a = p.parse_args()

    receipts, after = [], 0
    while True:
        out = qeval(a.rpc, a.realm, f"Receipts({a.capture}, {after}, 100)")
        page = [parse(l) for l in out.split("\n") if l]
        receipts += page
        if len(page) < 100:
            break
        after = page[-1]["window"]

    def text_of(r):
        if r["on_chain"]:
            return qeval(a.rpc, a.realm, f"ReceiptText({a.capture}, {r['window']})").encode()
        req = urllib.request.Request(f"{a.gateway}/ipfs/{cid(r['hash'])}?format=raw",
                                     headers={"Accept": "application/vnd.ipld.raw"})
        with urllib.request.urlopen(req, timeout=60) as resp:
            return resp.read(1 << 20)

    if not receipts:
        raise SystemExit(f"capture {a.capture} has no certified receipt")
    results = [check(a, r, text_of) for r in receipts]
    print(f"{sum(results)}/{len(results)} receipts verified")
    sys.exit(0 if all(results) else 1)


if __name__ == "__main__":
    main()
