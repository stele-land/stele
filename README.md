# Stele

**Public memory for what gets deleted.** Independent witnesses certify together what a web page or a post said, and the proof stays on gno.land after the author deletes or rewrites it. Anyone can check a receipt without trusting us.

> Work in progress for the Gnome Tavern hackathon.

## The problem

- **The web forgets.** 38 % of the pages that existed in 2013 were gone by 2023 ([Pew Research, 2024](https://www.pewresearch.org/data-labs/2024/05/17/when-online-content-disappears/)).
- **The powerful delete quietly.** In February 2026 the US State Department removed from public view all the posts its X accounts made before January 20, 2025 ([NPR](https://www.npr.org/2026/02/07/nx-s1-5704785/state-department-trump-posts-x)).
- **Trackers die with their platform.** Politwoops, which tracked deleted tweets of politicians, stopped in 2023 after Twitter disabled the feature it used to track deletions ([Nieman Lab](https://www.niemanlab.org/2023/02/after-a-decade-of-tracking-politicians-deleted-tweets-politwoops-is-no-more/)).

Tools like this keep dying the same way: they depend on one operator, one platform or one sponsor. Stele stores the record in a gno.land realm where anyone can verify it.

## How it works

```mermaid
flowchart LR
    W1[Witness 1] --> Q
    W2[Witness 2] --> Q
    W3[Witness 3] --> Q
    W4[Witness 4] -.-> Q
    W5[Witness 5] -.-> Q
    Q{{3 of 5 sign the same text}} --> R[(r/stele realm on gno.land)]
    R --> F[Receipts and the feed of deleted or modified content]
    R --> T[Long texts on IPFS, addressed by their hash]
```

1. **Someone asks for a capture** of a URL, or follows pages and X accounts through a watchlist.
2. **Five bonded witnesses fetch it on their own**, each from its own machine, and normalize the text with the same versioned rules, so that independent fetches give the same bytes.
3. **Three of them must sign the same text hash** for the same 5-minute window. The realm checks the Ed25519 signatures and certifies the receipt.
4. **Witnesses check again later.** When a page or post disappears or changes, a new receipt is certified, and the realm records it in the public feed.
5. **Anyone can verify a receipt** from the chain alone: the signed message, the signatures and the text hash are all there. Short texts are stored on chain, longer ones on IPFS under a CID derived from their hash, so no gateway has to be trusted.

The realm is the database: witnesses read their work from the realm state with `vm/qeval`, not from an indexer. The interface between the realm and the witnesses is `docs/CONTRACT.md`; its version 2 is in review in [#5](https://github.com/stele-land/stele/pull/5).

## What I measured

Before building the quorum, I checked that independent fetches give the same text. 61 real sources (20 terms of service, 15 news articles, 26 X posts) were fetched six times, from home Wi-Fi and 5G:

- **60 of 61 pages gave the same normalized text on every run.** Raw bytes matched for only 21 %, which is why witnesses sign the normalized text.
- **The 61st was a real deletion, caught live:** BFMTV deleted one of the sampled posts during the runs.

The spike, its results and the analysis are in [#10](https://github.com/stele-land/stele/pull/10).

## Status

The demo deployer admits and can remove witness keys. One wallet can
control several bonded keys, so a quorum alone does not establish operator
independence. See the [committee limitations](docs/CONTRACT.md#receipts).

| Part | State |
|---|---|
| Witness registration with a bond (`r/stele`, `witness/attest`) | Merged, deployed on Onyx |
| Contract v2: signed message, receipts, read functions | In review, [#5](https://github.com/stele-land/stele/pull/5) |
| Witness: normalization, X and web page connectors | In review, [#8](https://github.com/stele-land/stele/pull/8), [#9](https://github.com/stele-land/stele/pull/9), [#12](https://github.com/stele-land/stele/pull/12) |
| Witness: reading the realm, check planner, IPFS | In review, [#7](https://github.com/stele-land/stele/pull/7), [#11](https://github.com/stele-land/stele/pull/11), [#13](https://github.com/stele-land/stele/pull/13) |
| Verify a receipt yourself (Python and OpenSSL only) | In review, [#14](https://github.com/stele-land/stele/pull/14) |
| Receipts and quorum in the realm | Signature checks in review ([#4](https://github.com/stele-land/stele/pull/4)), the rest to do |
| Website | In review, [#18](https://github.com/stele-land/stele/pull/18) |

## Repository layout

| Path | Content |
|---|---|
| `realm/` | Gno packages: `p/attest`, `p/receipt`, `r/stele` |
| `witness/` | Witness bot (Go) |
| `web/` | Website, in review in [#18](https://github.com/stele-land/stele/pull/18) |
| `dev/` | Deployment script |
| `docs/` | Interface contract and deployment guide |

## Run the tests

```bash
(cd realm && gno test ./...)
(cd witness && go test ./...)
```

[Live on Onyx testnet](https://onyx.testnets.gno.land/r/g1k69mdwy5cnrxaqwqfkzp7rednzef4x5ccfalv0/stele/v3) · [Deployment guide](docs/DEPLOY.md)

[Run a witness on Onyx v3](docs/WITNESS.md)

### Local witness committee

Run `make up` with Docker Compose. The local gnodev chain admits and registers
five deterministic test keys at genesis using its pre-funded deployer wallet.
Each witness checks its registration before Docker reports it healthy.
Use `make logs` to follow the services and `make down` to remove the local stack
and its volumes.

`w1` through `w5` fetch the requested path and query from `fixtures:8095`.
Set the response through `http://localhost:8095/_fixtures` before requesting
a capture. The witnesses exchange signatures over the Compose network and
print the prepared calls as JSON in dry-run mode. Each witness keeps its journal in a separate
named volume across container recreations. Use `make down` before starting a
fresh chain to reset the journals along with the chain.

`w-cheat` deliberately signs conflicting text with the key of `w5`. It has
a separate journal and no extra committee seat. Its signed block is available
at `http://w-cheat:8080/attestations/<digest>` inside Compose. When a certified receipt
includes the same key on a different version, the witness prints a
`ReportEquivocation` call with both signatures. Other disagreements produce
`SubmitAttestation`. These keys and
the local witness image are for disposable tests only.
