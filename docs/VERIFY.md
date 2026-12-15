# Verify a receipt yourself

A Stele receipt says: at least k independent witnesses saw this text (or this deletion) at this URL during this 5-minute window. You don't have to trust Stele, the website or a gateway to check it. Everything is on chain, and the text is either on chain or on IPFS under an address derived from its hash.

## One command

You need Python 3 and OpenSSL 3 or later for Ed25519 (`openssl version`; I tested with 4.1). On macOS the system `openssl` is LibreSSL: install OpenSSL with `brew install openssl` and pass `--openssl /opt/homebrew/bin/openssl`. The script doesn't use the Go code of this repository:

```bash
python3 docs/verify.py --realm gno.land/r/<deployer>/stele/v2 --capture 42
```

For each certified receipt of capture 42 it prints the window, the status, how many signatures are valid, the witness keys, and whether the text matches its hash. It exits with `0` when every receipt is fully verified, `1` if any signature, quorum or text hash fails, and `2` when the signatures hold but some text could not be fetched (an IPFS gateway down, or a text over 1 MiB that only has its hash on record). Those receipts are listed as "text unavailable", never as verified. Options: `--rpc` and `--chain-id` (Onyx by default), `--k` (quorum, 3), `--gateway` (any IPFS gateway), `--openssl` (path to OpenSSL 3 or later).

## What it checks

1. **Reads the receipts** with `vm/qeval`, straight from a gno.land node: `Receipts(captureID, afterWindow, limit)` returns one line per receipt (format in [CONTRACT.md](CONTRACT.md)).
2. **Rebuilds the signed message** from the receipt fields, the chain ID and the realm path, exactly as described in "Message signed by each witness" in the contract, and hashes it with sha256.
3. **Checks every signature** with Ed25519 against that digest, and that at least k distinct witnesses signed. A receipt from another chain, another realm or another window doesn't verify.
4. **Checks the text** of an available page or post: from `ReceiptText` when it is stored on chain (texts up to 1024 bytes), otherwise from IPFS. The IPFS address is computed from the hash, `"b" + base32lower(0x01 0x55 0x12 0x20 || textHash)`, and what the gateway returns must hash to `textHash`, so the gateway can't lie either.

A deleted page or post (status `2`) or an unavailable account (status `3`) has no text: its receipt signs a hash of all zeros.

## Check the method on the test vector

The contract has a test vector with a known key. These commands rebuild its message, hash it and verify its signature with OpenSSL alone; they print `Signature Verified Successfully`:

```bash
python3 -c '
import struct, hashlib
lp = lambda s: struct.pack(">H", len(s.encode())) + s.encode()
text = "Nous ne relèverons pas la TVA en 2027."
m = (b"stele/v2" + lp("dev") + lp("gno.land/r/stele/stele") + struct.pack(">Q", 42)
     + struct.pack(">q", 1796040000) + bytes([1]) + lp("1") + hashlib.sha256(text.encode()).digest())
open("digest.bin", "wb").write(hashlib.sha256(m).digest())'
printf '302a300506032b6570032100%s' 17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f8 | xxd -r -p > pub.der
printf '%s' 4c944a64958405505fa560f78b03e755a728137e8f60d3820f3eb8960f1144d934ba4809691fde24dc9b0e670637aa0e022aeda15d60b7ba6ab6c0198cd68e0c | xxd -r -p > sig.bin
openssl pkeyutl -verify -pubin -keyform DER -inkey pub.der -rawin -in digest.bin -sigfile sig.bin
```

Change one character of the text and the same command fails.

## Limits

- The script checks that the keys signed, not that they belonged to registered witnesses at that time: the realm enforces that when it certifies a receipt, and there is no read function yet to list past witnesses. The keys are printed so you can compare them with the witness list.
- `Receipts` and `ReceiptText` are part of contract v2 and not deployed on Onyx yet. I tested the script against a local node that serves the contract's test vectors, including a text stored on chain, a text on IPFS and a tampered text.
