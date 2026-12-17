# Stele interface contract — v2

This document is the single source of truth between the realm and the witness bot.

## Changes from v1

- The quorum is on the normalized text only. `rawHash` and `cid` are removed
  from the signed message and from every call: T09 showed that the raw bytes
  differ between fetches for about 4 pages in 10 even when the text is identical.
- Each receipt carries a `status` (available, deleted, account unavailable) and
  the normalization version.
- After the first receipt of a capture, witnesses submit a new receipt only when
  the state changes. Receipts of a capture are ordered by window.
- The on-chain text is accepted only if it hashes to `textHash`.
- Witnesses can track new posts of watched X accounts with `TrackPost`.
- Witnesses find their work by reading `Captures` with `vm/qeval`, not by
  scanning blocks for events.

## Parameters (adjustable by the realm admin)

| Parameter | v2 value |
|---|---|
| Quorum k / n | 3 / 5 |
| Minimum capture price | 250000 ugnot |
| Witness bond | 100000000 ugnot |
| Capture window | 300 seconds |
| Max on-chain text | 1024 bytes |
| Max `operator` length | 64 characters |

## User-facing functions (direct wallet calls only)

```go
// -send ugnot = escrow. Returns the capture id.
Capture(cur realm, url string) uint64

// Returns the escrow of a capture that got no receipt before its deadline to
// its requester. Direct wallet call with no -send; any wallet may call it.
RefundCapture(cur realm, captureID uint64)

// Creates a watchlist and opens a page capture for each page target.
// everyMinutes is a multiple of 5 from 60 to 10080 (one week), or from 5 on
// gnodev's local chain (chain ID "dev"), for the end-to-end scenarios.
// -send ugnot = the first pot, at least the minimum capture price per target.
CreateWatchlist(cur realm, name string, targets string, everyMinutes int) uint64
// targets: one per line, a page URL or an X account (https://x.com/<handle>)
// (string slices cannot be passed as call arguments)

// -send ugnot = funds the watchlist pot. Any wallet may fund any watchlist.
Fund(cur realm, listID uint64)
// Read only. A copy of a watchlist. false means it does not exist.
GetWatchlist(listID uint64) (Watchlist, bool)
```

Required guard in these three functions, always as a pair:
`cur.Previous().IsUserCall()` AND the amount read with `unsafe.OriginSend()`.

`Capture` takes a single ugnot coin of at least the minimum capture price and
keeps it in the realm until the capture is settled. The URL must be an absolute
`http` or `https` URL with a host, valid UTF-8, at most 2048 bytes, with no
whitespace or control characters. The capture is a `once` capture whose
`startWindow` is the first window starting at or after the block time.

## Witness-facing functions

```go
// Deployer wallet only, no payment. Admission is consumed by registration.
AdmitWitness(cur realm, pubkey [32]byte)
EvictWitness(cur realm, pubkey [32]byte)

// -send ugnot = bond. proof is the witness's Ed25519 registration signature.
RegisterWitness(cur realm, pubkey [32]byte, operator string, proof [64]byte)

// Read the registration by public key. false means the key is not registered.
GetWitness(pubkey [32]byte) (Witness, bool)

// Direct wallet calls by the wallet that deposited the bond, with no -send.
RequestWitnessExit(cur realm, pubkey [32]byte)
WithdrawWitnessBond(cur realm, pubkey [32]byte)

// Opens a capture for a new post of an X account in the watchlist.
// Direct wallet call by the depositor of an active witness. Returns the capture
// id, or the existing one if the post is already tracked.
TrackPost(cur realm, listID uint64, pubkey [32]byte, url string) uint64

// The aggregated receipt, submitted by a single witness. Direct wallet call
// with no -send; any wallet may submit, the attestations are the authority.
SubmitReceipt(cur realm, captureID uint64, windowStart int64,
    status uint8, normVersion string, textHash [32]byte, text string,
    attestations []byte)
// attestations: k to n blocks of 96 bytes = public key (32) || signature (64)

// Stores the text of a certified available receipt submitted without it.
// Direct wallet call with no -send; any wallet may call it. The text must be
// at most the max on-chain text size and hash to the certified textHash.
AddReceiptText(cur realm, captureID uint64, windowStart int64, text string)

// A dissenting witness records what it saw. Direct wallet call with no -send;
// any wallet may submit, the attestation is the authority.
SubmitAttestation(cur realm, captureID uint64, windowStart int64,
    status uint8, normVersion string, textHash [32]byte, attestation []byte)
// attestation: a single 96-byte block

// Two conflicting signatures from the same witness, same capture, same window.
// Direct wallet call with no -send; any wallet may report.
ReportEquivocation(cur realm, captureID uint64, windowStart int64,
    pubkey [32]byte, versionA []byte, versionB []byte)
// version: status (1) || normVersion length (2, big-endian) || normVersion
//          || textHash (32) || signature (64)

// Read the slash of a witness key. false means the key was never slashed.
GetSlashedWitness(pubkey [32]byte) (Slash, bool)

// Read only. Captures with an id greater than afterID, in id order,
// at most limit lines (limit is capped at 100).
Captures(afterID uint64, limit int) string

// Read only. Certified receipts of a capture with a windowStart greater than
// afterWindow, in window order, at most limit lines (capped at 100).
// Panics if the capture does not exist.
Receipts(captureID uint64, afterWindow int64, limit int) string

// Read only. Deletions and modifications with an id greater than afterID,
// in id order, at most limit lines (capped at 100).
Changes(afterID uint64, limit int) string
// Read only. The text of a certified receipt, when it is stored on chain.
// Panics if there is no such receipt or its text is not on chain.
ReceiptText(captureID uint64, windowStart int64) string

// Read only, for other realms. They return gno.land/p/stele/receipt values.
// false means the capture or the receipt does not exist.
IsCertified(captureID uint64) bool
Content(captureID uint64) (receipt.Receipt, bool)   // latest certified receipt
LastText(captureID uint64) (receipt.Receipt, bool)  // latest available one
ReceiptAt(captureID uint64, windowStart int64) (receipt.Receipt, bool)

// Read only. Dissents recorded against a certified receipt, in submission
// order. Panics if there is no such receipt.
Dissents(captureID uint64, windowStart int64) string
```

`Captures` returns one line per capture, fields separated by a single space:

```
<id> <kind> <everyMinutes> <startWindow> <lastWindow> <lastStatus> <lastNormVersion> <lastTextHash> <url>
```

| Field | Value |
|---|---|
| `kind` | `once` (from `Capture`), `page` (watchlist page), `post` (from `TrackPost`) |
| `everyMinutes` | check interval of the watchlist for `page`, `0` otherwise |
| `startWindow` | first window starting at or after the capture was created (the `windowStart` of `CaptureRequested`) |
| `lastWindow`, `lastStatus` | last certified receipt, `0` before the first one |
| `lastNormVersion` | `normVersion` of the last certified receipt, `-` before the first one |
| `lastTextHash` | hex of the last certified `textHash`, `-` before the first one |

`url` is last because it is the only free-form field. The realm rejects URLs
that contain whitespace or control characters, and a `normVersion` that is
empty, is `-` or contains whitespace, so a line always splits into exactly nine
fields and `-` only ever means "no receipt yet". Readers still decide with `lastWindow`: `0` means no
receipt, and then `lastNormVersion` and `lastTextHash` must be `-`.
A witness reads every page with `afterID` set to the last id of the previous
page, until a page has fewer than `limit` lines.

**Check windows.** Every witness must pick the same `windowStart`, whenever it
read the capture, so check windows depend only on the capture:

- first receipt, for every kind: `startWindow`. If it passes without a certified
  receipt, `startWindow` + 1 h, + 2 h, and so on, until one is certified. For a
  `once` capture this stops at `startWindow` + 23 h (see the deadline below);
- `once`: nothing after the first receipt;
- `page`: every window that is a multiple of `everyMinutes` × 60 seconds;
- `post`: the X schedule below.

A witness checks during the window, or the next one at the latest, since the
realm accepts a receipt until the end of the next window. It compares what it fetches
with the last certified receipt and submits only on a change: another status,
`textHash` or `normVersion`. A deletion seen in window `w` is checked again in
window `w` + 600 s, and signed with that window only if it is seen again.
The two observations must be at least 600 s apart in real time: a witness that
first saw the deletion at `t` makes the second observation at or after
`max(w + 600, t + 600)`. Since `t < w + 600` (the realm accepts `w` until then),
that time always falls before `w` + 1200 s, while the confirming window is still
accepted. Every witness signs the same `windowStart`, `w` + 600 s, whatever time
it made its first observation.
This is one query per page whatever the time the witness was offline, and it
does not depend on how a node formats block results.

`Receipts` returns one line per certified receipt, fields separated by a single
space:

```
<windowStart> <status> <normVersion> <textHash> <textOnChain> <attestations>
```

| Field | Value |
|---|---|
| `textHash` | hex, all zeros when `status` is not `1` |
| `textOnChain` | `1` if `ReceiptText` returns the text, `0` if it is on IPFS only |
| `attestations` | hex of the `attestations` bytes of `SubmitReceipt`, as stored |

Everything needed to check a receipt without trusting the realm or Stele is
there: the signed message is rebuilt from these fields, the chain ID and the
realm path, and each attestation is checked against it (see
[VERIFY.md](VERIFY.md)).

Byte arguments are passed as **base64** (`[32]byte` = 44 characters,
`[64]byte` = 88 characters, including padding).

The deployer admits a key before registration. Admission reserves no seat.
`RegisterWitness` requires a direct wallet call, proof and the exact bond in
ugnot. Only a successful registration consumes admission. `EvictWitness`
revokes a pending admission or initiates the same delayed exit as the owner.
Only the depositor can withdraw. Re-registration requires fresh admission.
`GetWitness` returns the depositor (`Owner`), operator name, amount deposited
(`Bond` in ugnot), and `WithdrawAfter` (Unix seconds, zero for an active witness).
Requesting exit makes the witness inactive immediately. The bond stays locked
for 24 hours after the request so evidence of equivocation can still be
reported (see **Equivocation** below). After the delay the depositor can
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

### Tracking X posts

`TrackPost` accepts `https://x.com/<handle>/status/<id>` when `<handle>`
matches an X account target of the watchlist, case-insensitively. Captures are
deduplicated by post id. Discovery happens off chain and is not trusted: a
tracked post only matters once k witnesses certify a receipt for it.

## Message signed by each witness

Witnesses sign `sha256(message)` with their Ed25519 key, where message is the concatenation of:

| Field | Size | Encoding |
|---|---|---|
| `"stele/v2"` | 8 bytes | ASCII |
| chainID | 2 + n | 2-byte big-endian length, then UTF-8 |
| realm path | 2 + n | 2-byte big-endian length, then UTF-8 |
| captureID | 8 | uint64 big-endian |
| windowStart | 8 | int64 big-endian, Unix seconds |
| status | 1 | `1` = available, `2` = deleted, `3` = account unavailable |
| normVersion | 2 + n | 2-byte big-endian length, then UTF-8 |
| textHash | 32 | sha256 of the normalized text, all zeros when status ≠ 1 |

The realm rebuilds this message with `runtime.ChainID()` and its own path,
then checks it with `crypto/ed25519.Verify(pubkey, digest, signature)`.

## Witness signature exchange

Each witness publishes its own signed observation at
`GET /attestations/<hex digest>` and polls its configured peers for the same
digest. A match returns one raw 96-byte attestation. The collector checks the
signature and active committee membership before counting a distinct key
toward quorum. A missing or unreachable peer can be retried while the window
is open.

To test witness polling and quorum collection without broadcasting a
transaction, run a witness in dry-run mode against an RPC that exposes
`Captures`:

```sh
stele-witness run --dry-run -key witness.key -chain dev \
  -realm gno.land/r/stele/stele -rpc http://127.0.0.1:26657 \
  -listen 127.0.0.1:8081 -peers http://127.0.0.1:8082,http://127.0.0.1:8083 \
  -committee "$KEY1,$KEY2,$KEY3"
```

Use a distinct key and listen address for each witness. The dry-run committee
is a local list of three to five hex public keys, including the witness's own
key. Each process writes one JSON call per locally assembled quorum to stdout,
with `pkg_path`, `func`, and the ordered `args`. Signature exchange and
capture polling still run. Dry-run does not sign a wallet transaction or
broadcast it. X observations that need another post as a probe are skipped
when no probe is available.

The image `ghcr.io/stele-land/stele-witness` runs the same commands for
`linux/amd64` and `linux/arm64`. Keep the key and its journal in a volume
mounted at `/data`, and listen on all interfaces inside the container:

```sh
docker run --rm -v stele-witness:/data ghcr.io/stele-land/stele-witness \
  keygen -key /data/witness.key
docker run -d --name stele-witness -v stele-witness:/data -p 8081:8080 \
  --add-host=host.docker.internal:host-gateway \
  ghcr.io/stele-land/stele-witness run --dry-run -key /data/witness.key \
  -chain dev -realm gno.land/r/stele/stele -rpc http://host.docker.internal:26657 \
  -listen 0.0.0.0:8080 -peers http://peer-a:8080,http://peer-b:8080 \
  -committee "$KEY1,$KEY2,$KEY3"
```

`--add-host` lets the container reach a chain on the host under Linux too,
where the chain must listen on more than `127.0.0.1`; Docker Desktop already
provides that name. The image runs as uid 65532 and holds only the binary and
CA certificates. A named volume starts owned by that user; a host directory
must be writable by it. Every push to `main` that touches `witness/`
publishes `latest` and a `sha-` tag; a `v*` tag publishes its version.

Page capture requests connect only to public IP addresses, including after
redirects. Each poll processes up to four captures concurrently and queues
captures with the earliest expiring receipt windows first.

Reuse the receipt journal across restarts. It defaults to `KEY.receipts`
next to the signing key and can be set with `-state-dir`. It stores signed
observations and their normalized text. Keep the same journal with the key
if you move the witness, and keep it outside version control. The journal
removes receipts and their text once their two-window submission period ends.
It keeps a durable cutoff for closed windows so a restart or backward clock
adjustment cannot reopen a pruned window for signing.

## Receipts

**Quorum.** Each of the k to n blocks must contain a distinct active witness
key and a valid signature over the same digest. Reject the entire bundle on
any invalid block, including extras beyond k. The realm admits at most n
active witness keys. Requesting exit frees a seat immediately, even while
the bond is locked.

**Demo limitations.** The threshold counts distinct bonded keys. A single
wallet can register several keys and reach the threshold alone. Operator names
are self-reported, so the signatures do not establish operator independence.
The demo trusts the deployer to admit keys and evict offline witnesses.
Eviction frees a seat immediately and preserves the 24-hour bond delay.
The deployer cannot change k or n after deployment.

**Windows.** `windowStart` is a multiple of the capture window. The realm
accepts a receipt only if:

- `windowStart` is the window of the current block time or the one before it:
  `0 <= blockTime - windowStart < 2 × window`;
- `windowStart` is later than the last certified receipt of the same capture;
- `windowStart` is not before the capture's `startWindow`.

So receipts of a capture are strictly ordered, and a witness cannot backdate one.

**Escrow.** The first receipt of a `once` capture must have a `windowStart`
before `startWindow` + 24 h. Watchlist captures have no deadline. When a
receipt of a capture with an escrow is certified, the realm splits the
escrow equally between the witnesses whose attestations are in the receipt and
sends each share to the wallet that registered the witness. The first witness
of the bundle also gets the remainder of the division. A `once` capture is paid
by its first and only receipt; a watchlist capture is paid from the pot of its
list (see **Watchlist pot**).

A `once` capture with no receipt by then has failed. Once every window before the
deadline is closed, at `startWindow` + 24 h + 600 s, `RefundCapture` sends the
whole escrow back to the wallet that requested the capture.

**Watchlist pot.** A watchlist has a name of 1 to 64 bytes and 1 to 20
targets, one per line: a page URL, or an X account as `https://x.com/<handle>`.
Other `x.com` and `twitter.com` URLs are refused, since posts are tracked with
`TrackPost`. Every page capture of the list starts at the first window after
its creation. Each certified receipt of a capture of the list moves the minimum
capture price from the pot to the capture escrow, which pays the signers as
above, while the pot holds that much. The pot cannot be withdrawn: it only pays
witnesses.

**When to submit.** Witnesses submit the first receipt of a capture, then a new
receipt only when the state differs from the last certified one: another
`status`, another `textHash`, or another `normVersion`. The realm enforces it:
a `once` capture accepts a single receipt, and any other capture rejects a
receipt that does not change its state.

**Fields.** `status` is 1, 2 or 3. `textHash` is non-zero for status 1 and all
zeros otherwise. `normVersion` is valid UTF-8, at most 64 bytes, and is not
empty, not `-`, and has no whitespace or control characters.

**Dissents.** A witness that saw something other than a certified receipt can
record it with `SubmitAttestation`, signed exactly like a receipt for the same
capture and window. The realm accepts it only if:

- a receipt is certified for that capture and window, and the dissent differs
  from it: another `status`, `textHash` or `normVersion`, with the same field
  rules as a receipt;
- it is submitted less than 1 hour after `windowStart`;
- the key is an active witness that did not sign the receipt (signing both is
  equivocation) and has not dissented on it yet;
- the signature is valid.

Witnesses only sign a window when they see a change, so a witness that alone
sees a change has no receipt to dissent from, and nothing is recorded. A
dissent never changes the receipt or the capture state.

The witness (`stele-witness run`) dissents on its own: when the latest
certified window of a capture differs from the version it signed for that
window, it submits that same signed block, never a new signature. It stops
signing a window after 10 minutes, like the realm, but keeps the signed block
until the 1-hour period ends, so a receipt certified late in the window can
still be disputed.

`Dissents` returns one line per dissent:

```
<status> <normVersion> <textHash> <attestation>
```

`textHash` and the 96-byte `attestation` are hex.

**Equivocation.** A witness signs at most one version of a capture window. The
Go witness enforces it with its receipt journal, which keeps the first
signature of each window. An operator must never run the same key on two
machines with separate journals, or restart a witness without its journal
while a window it signed is still open. Two signatures by the same key over
different versions of the same capture and window prove that the witness lied
in at least one of them. `ReportEquivocation` accepts them only if:

- the key is registered, active or waiting for its exit delay;
- both versions follow the receipt field rules and both signatures are valid
  for that capture and window;
- the versions differ: another `status`, `textHash` or `normVersion`.

The realm then removes the witness, frees its seat, confiscates its whole bond
and emits `WitnessSlashed`. The key can never be admitted or register again.
The bond stays in the realm: it is not paid to the reporter, so a witness
cannot get it back by reporting itself from another wallet. Receipts the
witness already signed stay certified. Disagreeing with other witnesses is
never equivocation: each of them signed only one version.

`GetSlashedWitness` returns the registration as it was (`Witness`, with the
bond it lost), `CaptureID`, `WindowStart`, `Reporter` and `At` (Unix seconds).

**Changes.** When a certified receipt follows another one with the same
`normVersion`, the realm emits `ContentChanged`:

- `deleted` if the status went from available to deleted;
- `modified` if both are available with a different `textHash`.

A different `normVersion` sets a new baseline without `ContentChanged`, so a
normalizer upgrade never shows up as a modification. A status of account
unavailable is recorded but never reported as a deletion.

Each change is also stored. `Changes(afterID, limit)` lists them in order,
one line per change, fields separated by a single space:

```
<changeID> <kind> <captureID> <windowStart> <previousWindow> <listID> <url>
```

`windowStart` is the receipt that saw the change and `previousWindow` the one
before it, so both versions can be read with `ReceiptAt` or `ReceiptText`.
`listID` is `0` for a capture outside a watchlist. A reader pages through
them like `Captures`.

**Text.** The text is stored on chain only when `text` is the whole normalized
text, at most the max on-chain text size, and `sha256(text) == textHash`.
Otherwise `text` must be empty and only the hash is stored. If a short text
was left out, `AddReceiptText` can store it later against the certified hash.
The full text is then on IPFS as a single raw block (CIDv1, codec `raw` 0x55, sha2-256). Its CID
derives from the hash:

```
textCid = "b" + base32lower(0x01 0x55 0x12 0x20 || textHash)
```

With Kubo: `ipfs add --cid-version 1 --raw-leaves --chunker size-1048576`, or
`ipfs block put --cid-codec raw --mhtype sha2-256`. Both give this CID for a text
of at most 1 MiB. A longer text is not stored on IPFS. Readers check
what they fetch against `textHash`, so any gateway will do.

**Citing a receipt from another realm.** A pure package cannot read realm
state, so `gno.land/p/stele/receipt` only defines the `Receipt` type, the
status constants, `StatusName` and `TextCID`. A realm that cites a proof
imports it together with the Stele realm and calls `IsCertified`, `Content`,
`LastText` or `ReceiptAt`. `LastText` returns the latest receipt that saw the
text available, so a realm can still quote a text after a later receipt says
it was deleted. These are plain reads: they need no payment, change nothing,
and cost the same however long the capture history is. `Receipt` carries the capture id, URL, window, status, normalization
version, text hash, the text when it is on chain, and the public keys of the
witnesses that signed. The value is a copy, so changing it does not change the
realm. A realm that must not trust the Stele realm can still check the
signatures itself with `gno.land/p/stele/attest`.

## Events emitted by the realm (`chain.Emit`)

| Event | Attributes |
|---|---|
| `CaptureRequested` | `id`, `url`, `windowStart` |
| `ReceiptCertified` | `id`, `windowStart`, `status`, `textHash`, `witnesses` |
| `DissentRecorded` | `id`, `windowStart`, `status`, `textHash`, `witness` |
| `WatchlistCreated` | `listID`, `pages`, `accounts`, `everyMinutes`, `pot` |
| `WatchlistFunded` | `listID`, `amount`, `funder` |
| `ContentChanged` | `changeID`, `listID`, `id`, `url`, `kind` (`deleted` or `modified`), `windowStart`, `previousWindow` |
| `WitnessSlashed` | `pubkey`, `captureID`, `windowStart`, `bond` |
| `EscrowPaid` | `id`, `amount` |
| `EscrowRefunded` | `id`, `amount`, `requester` |

In `ReceiptCertified`, `textHash` is hex and `witnesses` lists the hex public
keys of the attestations, comma-separated, in bundle order. In
`DissentRecorded`, `textHash` and `witness` (the public key) are hex. In
`WitnessSlashed`, `pubkey` is hex and `bond` is the confiscated amount in ugnot.

Events are for indexers and the web front end. Witnesses do not depend on them:
they read `Captures` (see above).

## Witness rules

**X posts** are fetched through `cdn.syndication.twimg.com/tweet-result` (no
key). A post deleted by its author answers `200` with a `TweetTombstone` whose
text starts with "This post was deleted by the post author." (with `lang=en`);
an id that never existed answers `404`. New posts of a watched account are found from
free public timelines, with retries.

The text of a post is `@<handle>`, a newline, then the post text with every
`t.co` link replaced by its expanded URL and media links removed. Link targets
are not compared across sources: X and FxTwitter can disagree on `http` versus
`https` for the same link.

A **long post** (the syndication answer has `note_tweet`) is truncated in the
syndication text. Its full text comes from `api.fxtwitter.com/<handle>/status/<id>`
(`raw_text` and its facets). That answer is accepted only if it is for the same
post id and author, and if its displayed text (links as displayed, media links
removed) starts with the displayed syndication text. Otherwise the witness does
not sign for that window.

| When | Check |
|---|---|
| `startWindow` (see check windows) | first receipt |
| Post time + 1 h, when the edit window closes | final text |
| Post time + 6 h, + 24 h, + 7 days, + 30 days | still there? |

The post time is the one encoded in the id of the tracked post:
`(id >> 22) + 1288834974657` milliseconds. The schedule depends only on that id,
so every witness gets the same windows, whenever it discovered the post and
whatever edits it saw.

- An edited post still answers with its old text and `isStaleEdit: true`. The
  witness reads the last id of `edit_control.edit_tweet_ids` and certifies
  that version.
- A tombstone saying the author deleted the post is a deletion once FxTwitter
  also answers `NOT_FOUND` for it. Any other tombstone (protected account,
  restricted post) is not signed.
- A `404` is a deletion only if FxTwitter also answers `NOT_FOUND` for the post
  and another post of the same account still answers on syndication: a post can
  be hidden from syndication without being deleted. If the other post is gone
  too, the status is account unavailable. In any other case the witness does
  not sign.
- A deletion is signed only after a second check at least 600 s later (see check windows above).
- Each check uses the first window that starts at or after the scheduled time:
  `windowStart = ceil(t / 300 000) × 300` for a scheduled time `t` in
  milliseconds (post time + delay). A time that is already on a window boundary
  keeps that window. Every witness gets the same `windowStart` from the post id.

**Web pages** are checked every `everyMinutes` of their watchlist, on the
windows defined above. Every witness sends the same request headers (see
`witness/page`). A page that declares `"isAccessibleForFree": false` (schema.org) is
certified as what a non-subscriber could see.

- A `404` or `410` on the page itself is a deletion.
- A page with an Open Terms Archive declaration follows redirects: terms pages
  often move or redirect by language, and the declaration selects the content.
- Any other page that redirects to another page is not signed. Scheme, `www.`,
  a trailing slash and the fragment don't count as another page. A deleted
  article may redirect to the home page, and an edited headline often changes
  the URL, so neither can be told apart from a deletion.
- Any other answer (blocked, `429`, server error) is not signed.

**Who is watched**: public accounts and organizations only, such as elected
officials, institutions, media and companies.

## Normalization (version in `witness/normalize/VERSION`)

1. the Open Terms Archive declaration of the URL, if it has one;
2. otherwise a main-text extractor (pinned version). If it fails, the witness
   does not sign.

Declarations are pinned in `witness/normalize/declarations` (with their source
commit) and are part of the version: changing them changes `VERSION`. A URL has
a declaration when it is the `fetch` URL of one of their documents, ignoring a
trailing slash. When several documents share a URL, "Terms of Service" wins,
then the type that sorts first. Documents that need client scripts, filters or
`combine` are not used.

Output: UTF-8 NFC, collapsed whitespace. The hash covers this output.
The text of an unchanged page must stay identical over time: blocks that change
on every visit (promotions, "related" boxes) must be dropped. The content of
`VERSION` is the `normVersion` signed in every receipt.

## Test vector

Test key: seed = sha256("stele test witness 1").
chainID = "dev", realm = "gno.land/r/stele/stele", captureID = 42, normVersion = "1".

Available: windowStart = 1796040000, status = 1,
text = "Nous ne relèverons pas la TVA en 2027.".

| Value | Expected |
|---|---|
| pubkey | `17aa9dd1f4c17864427106d6e1fb716a405b86b74930d654d6d67c9a7bdf96f8` |
| textHash | `2ff512b6c32124c41dca75800df3b1b22ed9aef4f8253d87030ea32e545b7524` |
| textCid | `bafkreibp6ujlnqzbetcb3stvqag7hmnsf3m255hyeu6yoayoumxfiw3veq` |
| message | `7374656c652f763200036465760016676e6f2e6c616e642f722f7374656c652f7374656c65000000000000002a000000006b0d6540010001312ff512b6c32124c41dca75800df3b1b22ed9aef4f8253d87030ea32e545b7524` |
| digest | `a91a6b6fb17464c602e6be75bb50988040fc0038a0830df8a81f0be5ed13fac2` |
| signature | `4c944a64958405505fa560f78b03e755a728137e8f60d3820f3eb8960f1144d934ba4809691fde24dc9b0e670637aa0e022aeda15d60b7ba6ab6c0198cd68e0c` |

Deleted: windowStart = 1796126400, status = 2, textHash = all zeros.

| Value | Expected |
|---|---|
| digest | `8e6822e236fad2ffc612af7be187f1823a2a08d440ce874adb1894d312ff810a` |
| signature | `81f9dd8f55a4d3765eecf101cf50d206cd347e4f5534f284b085abeba0553d9a65cb033d4d40bea2d8459a6c77ff8d05eeb3d15bbbe7424ce76a39d379ed600d` |

Both the realm (gno test) and the bot (Go test) must reproduce these digests and
accept these signatures.

## Next version: anchored logs

Planned after the hackathon. Each witness would keep its observations off chain
and anchor a Merkle root of its log on chain every few minutes (RFC 9162 tree).
Only deletions, modifications and requested snapshots would then go on chain,
with inclusion proofs against roots that were already anchored. It writes far
less on chain, but it needs a Merkle log in the bot and proof checks in the
realm.
