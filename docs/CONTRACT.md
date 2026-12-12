# Stele interface contract — v1

This document is the single source of truth between the realm and the witness bot.

## Parameters (adjustable by the realm admin)

| Parameter | v1 value |
|---|---|
| Quorum k / n | 3 / 5 |
| Minimum capture price | 250000 ugnot |
| Witness bond | 100000000 ugnot |
| Capture window | 300 seconds |
| Max short text | 1024 bytes |
| Max `operator` length | 64 characters |

## User-facing functions (direct wallet calls only)

```go
// -send ugnot = escrow. Returns the capture id.
Capture(cur realm, url string) uint64

// Creates a watchlist. everyMinutes >= 60.
CreateWatchlist(cur realm, name string, urls string, everyMinutes int) uint64
// urls: one URL per line (string slices cannot be passed as call arguments)

// -send ugnot = funds the watchlist pot.
Fund(cur realm, listID uint64)
```

Required guard in these three functions, always as a pair:
`cur.Previous().IsUserCall()` AND the amount read with `unsafe.OriginSend()`.

## Witness-facing functions

```go
// -send ugnot = bond. proof is the witness's Ed25519 registration signature.
RegisterWitness(cur realm, pubkey [32]byte, operator string, proof [64]byte)

// Read the registration by public key. false means the key is not registered.
GetWitness(pubkey [32]byte) (Witness, bool)

// Direct wallet calls by the wallet that deposited the bond, with no -send.
RequestWitnessExit(cur realm, pubkey [32]byte)
WithdrawWitnessBond(cur realm, pubkey [32]byte)

// The aggregated receipt, submitted by a single witness.
SubmitReceipt(cur realm, captureID uint64, windowStart int64,
    textHash [32]byte, rawHash [32]byte, cid string, shortText string,
    attestations []byte)
// attestations: k blocks of 96 bytes = public key (32) || signature (64)

// A dissenting witness records what it saw.
SubmitAttestation(cur realm, captureID uint64, windowStart int64,
    textHash [32]byte, rawHash [32]byte, cid string, attestation []byte)
// attestation: a single 96-byte block

// Two conflicting signatures from the same witness, same capture, same window.
ReportEquivocation(cur realm, captureID uint64, windowStart int64,
    pubkey [32]byte, versionA []byte, versionB []byte)
// version: textHash (32) || rawHash (32) || cid length (2, big-endian) || cid || signature (64)
```

Byte arguments are passed as **base64** (`[32]byte` = 44 characters,
`[64]byte` = 88 characters, including padding).

`RegisterWitness` requires a direct wallet call and the exact bond in ugnot.
`GetWitness` returns the depositor (`Owner`), operator name, amount deposited
(`Bond` in ugnot), and `WithdrawAfter` (Unix seconds, zero for an active witness).
Requesting exit makes the witness inactive immediately. The bond stays locked
for 24 hours after the request so evidence of equivocation can still be
submitted once slashing is implemented. After the delay the depositor can
withdraw the remaining bond, which removes the registration.

### Witness registration proof

The witness signs `sha256(message)` with its Ed25519 private key. Concatenate
the ASCII prefix `stele/register/v1`, the chain ID, the full deployed realm path,
the depositor's canonical Bech32 wallet address, the operator name, and the raw
32-byte witness public key, in that order. Each of the four string fields after
the prefix is UTF-8 bytes preceded by its byte length as a 4-byte big-endian
unsigned integer. The prefix and public key have no length prefix.

The realm uses its own chain ID and deployed path, and the address of the
wallet making the call. A proof for a different wallet, chain, realm, key, or
operator is invalid. The Go witness can compute the digest with
`attest.RegistrationDigest`.

Registration test vector using the test key below:
`chainID = "dev"`, `realmPath = "gno.land/r/stele/stele"`,
`owner = "g1wdjkuer9wgc47h6lta047h6lta047h6l56jtjc"`, `operator = "témoin"`.

| Value | Expected hex |
|---|---|
| Digest | `aea765155b8148dc790f7559094af50212883831ee25a1f6a044fe999c365bd9` |
| Proof | `5b6a7a92d040d6024b9b55a356cbce77fd51397990d5f67c4b558d2909c7860cc3dd4ca105c716ba724af6e0634e0158ed66a483b737cc4b75ada0a800e64208` |

## Message signed by each witness

Witnesses sign `sha256(message)` with their Ed25519 key, where message is the concatenation of:

| Field | Size | Encoding |
|---|---|---|
| `"stele/v1"` | 8 bytes | ASCII |
| chainID | 2 + n | 2-byte big-endian length, then UTF-8 |
| realm path | 2 + n | 2-byte big-endian length, then UTF-8 |
| captureID | 8 | uint64 big-endian |
| windowStart | 8 | int64 big-endian, Unix seconds |
| textHash | 32 | sha256 of the normalized text |
| rawHash | 32 | sha256 of the raw HTML |
| cid | 2 + n | 2-byte big-endian length, then UTF-8 |

The realm rebuilds this message with `runtime.ChainID()` and its own path,
then checks it with `crypto/ed25519.Verify(pubkey, digest, signature)`.

## Events emitted by the realm (`chain.Emit`)

| Event | Attributes |
|---|---|
| `CaptureRequested` | `id`, `url`, `windowStart` |
| `ReceiptCertified` | `id`, `textHash`, `witnesses` |
| `ContentChanged` | `listID`, `url`, `kind` (`deleted` or `modified`), `receiptID` |
| `WitnessSlashed` | `pubkey`, `captureID` |

There is no event for periodic checks: a chain emits nothing without a transaction.
Witnesses read the realm state to find which watchlist pages are due.

## Normalization (version in `witness/normalize/VERSION`)

1. Open Terms Archive declaration if the URL has one;
2. otherwise a main-text extractor (pinned version);
3. otherwise the RSS feed.

Output: UTF-8 NFC, collapsed whitespace. The hash covers this output.

## Test vector

Test key: seed = sha256("stele test witness 1").
chainID = "dev", realm = "gno.land/r/stele/stele", captureID = 42, windowStart = 1796040000,
text = "Nous ne relèverons pas la TVA en 2027.",
HTML = "<html><body><p>Nous ne relèverons pas la TVA en 2027.</p></body></html>",
cid = "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi".

| Value | Expected |
|---|---|
| pubkey | `17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f8` |
| textHash | `2ff512b6c32124c41dca75800df3b1b22ed9aef4f8253d87030ea32e545b7524` |
| rawHash | `f33f3e86b78a890d2ddbf6aa1b0898ce14c36d0b24cdc5a9b9d3c01e47776e87` |
| digest | `d6f73c605a84e19932561020d9ccc0579c6b113ea7f8e41bb114a58f93e836fd` |
| signature | `70524786cae86508d514da827196b1a2b70658bbdd61ece2911ec1499f8510956cd5c702b4c458b9a5be3cf4b46cb708bc47364891177a5986c6263efd355d0d` |

Both the realm (gno test) and the bot (Go test) must reproduce this digest and accept this signature.
