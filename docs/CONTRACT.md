# Stele interface contract — v2

This document is the single source of truth between the realm and the witness bot.

## Model

Witnesses observe pages and posts off chain and keep every observation in a
log. At the end of each anchor period, each witness publishes the Merkle root of
its log on chain. Content goes on chain only when there is an event: a deletion,
a modification, or a snapshot that someone asked for. The event carries, for k
witnesses, a proof that their observation is in a root that was already
anchored.

- An anchored root proves that its observations existed at that block height
  and have not been changed since.
- Witnesses agree on `textHash` only. The raw bytes differ between fetches
  (nonces, timestamps, live counters), so `rawHash` and `rawCid` are per-witness
  evidence.
- A witness is authenticated by the address that sends its `AnchorRoot` call.
  There is no separate signing key.

## Parameters (adjustable by the realm admin)

| Parameter | v2 value |
|---|---|
| Quorum k / n | 3 / 5 |
| Anchor period | 600 seconds |
| Max on-chain text | 1024 bytes |
| Witness bond | 100000000 ugnot |
| Minimum capture price | 250000 ugnot |
| Max `operator` length | 64 characters |

## Observation

An observation is one witness looking at one subject at one time. Its leaf is
the concatenation of:

| Field | Size | Encoding |
|---|---|---|
| `"stele/obs/v2"` | 12 bytes | ASCII |
| subject | 2 + n | 2-byte big-endian length, then UTF-8 |
| kind | 1 | `1` = seen, `2` = deleted, `3` = account unavailable |
| observedAt | 8 | int64 big-endian, Unix seconds |
| textHash | 32 | sha256 of the normalized text; all zeros when kind ≠ 1 |
| rawHash | 32 | sha256 of the raw bytes this witness received |
| rawCid | 2 + n | 2-byte big-endian length, then UTF-8 (may be empty) |

Subject: `x:<post id>` for an X post, otherwise the canonical URL.

### Text address

Witnesses store the normalized text on IPFS as a single raw block: CIDv1,
codec `raw` (0x55), multihash sha2-256. Its CID is derived from `textHash`:

```
textCid = "b" + base32lower(0x01 0x55 0x12 0x20 || textHash)
```

The text must stay under 1 MiB. With Kubo:
`ipfs add --cid-version 1 --raw-leaves --chunker size-1048576`.

## Log and anchors

Each witness builds a Merkle tree over the observations of a period, as in
[RFC 9162 §2.1](https://www.rfc-editor.org/rfc/rfc9162#section-2.1):

- leaf node: `sha256(0x00 || leaf)`;
- inner node: `sha256(0x01 || left || right)`, splitting at the largest power
  of two smaller than the tree size.

`golang.org/x/mod/sumdb/tlog` implements the same hashing for the witness side.

At the end of a period with at least one new observation, the witness calls
`AnchorRoot`. It may anchor earlier, right after it sees a deletion, so the
event can be revealed sooner. Witnesses keep every observation, its raw bytes
and its text for as long as the subject is watched.

## Witness-facing functions

```go
// -send ugnot = bond. The caller's address is the witness identity.
RegisterWitness(cur realm, operator string)

// Publishes the root of the caller's log for one period. Returns the anchor id.
AnchorRoot(cur realm, root [32]byte, treeSize uint32) uint64
```

## User-facing functions (direct wallet calls only)

```go
// -send ugnot = escrow. Asks the witnesses for a snapshot. Returns the capture id.
Capture(cur realm, url string) uint64

// Creates a watchlist. everyMinutes >= 60.
CreateWatchlist(cur realm, name string, targets string, everyMinutes int) uint64
// targets: one per line, a URL or an X account (https://x.com/<handle>)

// -send ugnot = funds the watchlist pot.
Fund(cur realm, listID uint64)
```

Required guard in these three functions, always as a pair:
`cur.Previous().IsUserCall()` AND the amount read with `unsafe.OriginSend()`.

## Events (callable by anyone, usually a witness)

```go
// k witnesses saw this text.
RevealSnapshot(cur realm, subject string, text string, textHash [32]byte, proofs []byte)

// k witnesses saw the old text, then k witnesses saw the subject deleted,
// unavailable or with a new text.
RevealChange(cur realm, subject string,
    oldText string, oldTextHash [32]byte, oldProofs []byte,
    newKind uint8, newText string, newTextHash [32]byte, newProofs []byte)
```

Byte arguments are passed as **base64** (`[32]byte` = exactly 44 characters).
For a deletion or an unavailable account, `newText` is empty and `newTextHash`
is all zeros.

`proofs` is a concatenation of blocks, one per witness:

| Field | Size | Encoding |
|---|---|---|
| anchorID | 8 | uint64 big-endian |
| leafIndex | 4 | uint32 big-endian |
| observedAt | 8 | int64 big-endian |
| rawHash | 32 | bytes |
| rawCid | 2 + n | 2-byte big-endian length, then UTF-8 |
| path length | 1 | number of hashes in the path |
| path | 32 × length | inclusion proof, bottom to top |

For each block the realm:

1. rebuilds the leaf from `subject`, the kind (`1` for snapshots and the old
   side, `newKind` for the new side), `observedAt`, the text hash, `rawHash`
   and `rawCid`;
2. checks the inclusion proof against the root and `treeSize` of `anchorID`
   ([RFC 9162 §2.1.3.2](https://www.rfc-editor.org/rfc/rfc9162#section-2.1.3.2));
3. checks that `observedAt` is not later than the anchor's block time;
4. takes the witness from the anchor's author.

The realm accepts the event when:

- each side has k distinct registered witnesses;
- for `RevealChange`, every old-side anchor is at a lower block height than every
  new-side anchor, and the new side is a deletion, an unavailable account or a
  different `textHash`;
- if a text is at most the max on-chain text size and `sha256(text)` equals its
  hash, it is stored as the full text. Otherwise it is stored as an excerpt and
  the full text is at `textCid`.

`RevealChange` with `newKind = 3` is stored but not shown as a deletion.

## Events emitted by the realm (`chain.Emit`)

| Event | Attributes |
|---|---|
| `CaptureRequested` | `id`, `url` |
| `RootAnchored` | `id`, `witness`, `treeSize` |
| `SnapshotCertified` | `subject`, `textHash`, `witnesses` |
| `ChangeCertified` | `subject`, `kind`, `oldTextHash`, `newTextHash`, `witnesses` |

## Witness rules

**X accounts.** Discovery only tells a witness which posts to observe and is not
trusted. Each witness discovers on its own from free public timelines, with
retries. A post is fetched through `cdn.syndication.twimg.com/tweet-result`
(no key; a missing post answers `404`).

| When | Observation |
|---|---|
| At discovery | seen |
| When the edit window closes (`edit_control.editable_until_msecs`) | seen: the final text |
| +6 h, +24 h, +7 days, +30 days | seen, deleted or account unavailable |

- After a `404`, the witness fetches another recent post of the same account.
  If that one answers, the observation is `deleted`; if not, it is
  `account unavailable`.
- A witness records either only after two failed checks at least 10 minutes apart.

**Web pages.** Observed every `everyMinutes` of their watchlist.
A page that declares `"isAccessibleForFree": false` (schema.org) is certified
as a partial page: what a non-subscriber could see.

**Who is watched.** Public accounts and organizations only: elected officials,
institutions, media, companies.

## Normalization (version in `witness/normalize/VERSION`)

1. Open Terms Archive declaration if the URL has one;
2. otherwise a main-text extractor (pinned version);
3. otherwise the RSS feed.

Output: UTF-8 NFC, collapsed whitespace. The hash covers this output.
The text of an unchanged page must stay identical over time, so blocks that
change on every visit (promotions, "related" boxes) must be dropped.

## Test vector

Three observations, in this order:

- A: subject = `https://example.org/tva`, kind 1, observedAt = 1796040000,
  text = "Nous ne relèverons pas la TVA en 2027.",
  raw = "<html><body><p>Nous ne relèverons pas la TVA en 2027.</p></body></html>",
  rawCid = "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi".
- B: same subject, kind 2, observedAt = 1796126400, textHash = zeros,
  raw = empty, rawCid = empty.
- C: subject = `x:20`, kind 1, observedAt = 1796040060,
  text = "@jack just setting up my twttr", raw = `{}`, rawCid = empty.

| Value | Expected |
|---|---|
| textHash (A) | `2ff512b6c32124c41dca75800df3b1b22ed9aef4f8253d87030ea32e545b7524` |
| rawHash (A) | `f33f3e86b78a890d2ddbf6aa1b0898ce14c36d0b24cdc5a9b9d3c01e47776e87` |
| textCid (A) | `bafkreibp6ujlnqzbetcb3stvqag7hmnsf3m255hyeu6yoayoumxfiw3veq` |
| leaf node A | `409ebf2c55417f894e07a91c91354884d63885b644622d8c5fa043324613993c` |
| leaf node B | `9bc742f212344ab2e5aa5af1f1752914b3efdef4a2dc11fefcbf55a348e9537a` |
| leaf node C | `f2bf1dfb87a9d04ffa9d979f640fbbce797820e767893dd88b82b84e1119fe08` |
| root (size 3) | `3f2f9a5257e4a0bbcc6fd6f415dead79a306365c8031edd4f39ee255140224fe` |
| proof for A (index 0) | `9bc742f2…e9537a`, `f2bf1dfb…19fe08` (leaf nodes B and C) |
| proof for C (index 2) | `a02b444abd5e437dcd52244c04427a6bb186b227e7c59806d0a43a31d7610e2e` |

Leaf A in hex:
`7374656c652f6f62732f7632001768747470733a2f2f6578616d706c652e6f72672f74766101000000006b0d65402ff512b6c32124c41dca75800df3b1b22ed9aef4f8253d87030ea32e545b7524f33f3e86b78a890d2ddbf6aa1b0898ce14c36d0b24cdc5a9b9d3c01e47776e87003b62616679626569676479727a74357366703775646d37687537367568377932366e6633656675796c71616266336f636c67747179353566627a6469`

Both the realm (gno test) and the witness (Go test) must reproduce the root and
accept both proofs.

## Not in v2

- How the watchlist pot and the capture escrow pay witnesses.
- Slashing. Bonds are kept.
