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

### Run a witness on Onyx v3

The [v3 realm](https://onyx.testnets.gno.land/r/g1k69mdwy5cnrxaqwqfkzp7rednzef4x5ccfalv0/stele/v3)
accepts witness registrations and receipts. Start from the repository root.
Use a funded Onyx wallet in `gnokey` with at least 100 test GNOT for the bond
plus transaction fees. Each operator generates a separate witness key and
keeps that private key on their machine.

```bash
mkdir -p dev/data/onyx-witness
(cd witness && go build -o bin/stele-witness ./cmd/stele-witness)

cat > dev/data/onyx-witness/witness.env <<'EOF'
STELE_CHAIN=onyx-1
STELE_RPC=https://rpc.onyx.testnets.gno.land:443
STELE_REALM=gno.land/r/g1k69mdwy5cnrxaqwqfkzp7rednzef4x5ccfalv0/stele/v3
STELE_KEY=dev/data/onyx-witness/witness.key
STELE_WALLET=REPLACE_WITH_YOUR_GNOKEY_NAME
STELE_OWNER=REPLACE_WITH_YOUR_G1_ADDRESS
STELE_OPERATOR='Stele Mac 2'
STELE_LISTEN=127.0.0.1:8080
STELE_COMMITTEE=''
STELE_PEERS=''
EOF

source dev/data/onyx-witness/witness.env
if [ ! -e "$STELE_KEY" ]; then
  (umask 077; witness/bin/stele-witness keygen -key "$STELE_KEY" > "${STELE_KEY%.key}.pub")
fi
cat "${STELE_KEY%.key}.pub"
```

Send the public key shown above to the v3 deployer. The deployer wallet calls
`AdmitWitness` with that 32-byte public key encoded in base64. The v3 deployer
address is `g1k69mdwy5cnrxaqwqfkzp7rednzef4x5ccfalv0`. Use the signing tool
that holds that wallet. For a deployer wallet available through `gnokey`, the
equivalent command is:

```bash
PUBKEY_B64=$(printf '%s' "$NEW_WITNESS_PUBKEY_HEX" | xxd -r -p | base64 | tr -d '\n')
gnokey maketx call -chainid "$STELE_CHAIN" -remote "$STELE_RPC" \
  -pkgpath "$STELE_REALM" -func AdmitWitness -args "$PUBKEY_B64" \
  -gas-fee 30000ugnot -gas-wanted 15000000 -simulate test -broadcast "$DEPLOYER_KEY"
```

After admission, the operator signs a proof bound to their wallet, operator
name, chain and realm, then registers from that same wallet:

```bash
PUBKEY_B64=$(xxd -r -p "${STELE_KEY%.key}.pub" | base64 | tr -d '\n')
PROOF=$(witness/bin/stele-witness proof -key "$STELE_KEY" -chain "$STELE_CHAIN" \
  -realm "$STELE_REALM" -owner "$STELE_OWNER" -operator "$STELE_OPERATOR")
PROOF_B64=$(printf '%s\n' "$PROOF" | awk '$1 == "proof" { print $2 }' | xxd -r -p | base64 | tr -d '\n')

gnokey maketx call -chainid "$STELE_CHAIN" -remote "$STELE_RPC" \
  -pkgpath "$STELE_REALM" -func RegisterWitness \
  -args "$PUBKEY_B64" -args "$STELE_OPERATOR" -args "$PROOF_B64" \
  -send 100000000ugnot -gas-fee 30000ugnot -gas-wanted 15000000 \
  -simulate test -broadcast "$STELE_WALLET"

gnokey query vm/qeval -remote "$STELE_RPC" \
  -data "$STELE_REALM.GetWitness([32]byte{$(fold -w2 "${STELE_KEY%.key}.pub" | awk '{printf "0x%s,", $0}')})"
```

The query should return the operator, a bond of `100000000` ugnot, an exit
timestamp of zero, and `true`.

#### Certify a capture with three witnesses

Repeat key creation, admission and registration on a separate machine for
the third witness. Use a distinct operator name and key. Put all three
public keys (hex, comma-separated) in `STELE_COMMITTEE` on all three
machines. On the first Mac, reuse its existing key in `dev/data/onyx-mac/`.
The registered public key for `Stele Mac 1` is
`3f26c0e52967683ed5260110eec31061295cd2df98c66757a489aa4a2e380085`.

Connect the hosts through a private network. On each host, set
`STELE_LISTEN` to its own private network IP and port, for example
`10.0.0.12:8080`. Set `STELE_PEERS` to the other two hosts' reachable base
URLs, for example `http://10.0.0.11:8080,http://10.0.0.13:8080`. Use the
addresses assigned by your network. Each host's loopback address serves
only that host. The server serves `GET /attestations/<digest>` and returns
404 at the root.

Start or restart the three witnesses with the updated configuration.
Run the following command on each host after sourcing its own config:

```bash
witness/bin/stele-witness run --dry-run -key "$STELE_KEY" -chain "$STELE_CHAIN" \
  -realm "$STELE_REALM" -rpc "$STELE_RPC" -listen "$STELE_LISTEN" \
  -committee "$STELE_COMMITTEE" -peers "$STELE_PEERS" \
  | tee "${STELE_KEY%.key}.calls.jsonl"
```

Once all three are polling, create a fresh test capture for a predictable
signing window:

```bash
gnokey maketx call -chainid "$STELE_CHAIN" -remote "$STELE_RPC" \
  -pkgpath "$STELE_REALM" -func Capture -args 'https://example.com/' \
  -send 250000ugnot -gas-fee 30000ugnot -gas-wanted 15000000 \
  -simulate test -broadcast "$STELE_WALLET"
```

The new capture opens at the next five-minute boundary. Capture #1 can also
be certified in a later retry window while it remains open. Each retry
starts one hour after the previous window and the capture expires 24 hours
after its first window starts. Three witnesses must sign the same digest
for the same window. Broadcast the receipt before the end of the following
five-minute window.

The witness prints a `SubmitReceipt` JSON line once it collects three valid
signatures. Copy that one line to `receipt-call.json` on the machine that
will submit it. Run the following in Bash with `jq` installed. Set
`CAPTURE_ID` to the ID returned by `Capture` (or `1` for the existing test).
One funded wallet submits the bundled receipt.

```bash
submit_receipt() {
  local arg
  local -a call_args=()
  jq -e --arg realm "$STELE_REALM" --arg id "$CAPTURE_ID" \
    '.pkg_path == $realm and .func == "SubmitReceipt" and
     (.args | length == 7) and .args[0] == $id' receipt-call.json >/dev/null || return 1
  while IFS= read -r -d '' arg; do
    call_args+=(-args "$arg")
  done < <(jq -j '.args[] | . + "\u0000"' receipt-call.json)
  gnokey maketx call -chainid "$STELE_CHAIN" -remote "$STELE_RPC" \
    -pkgpath "$STELE_REALM" -func SubmitReceipt "${call_args[@]}" \
    -gas-fee 100000ugnot -gas-wanted 50000000 -simulate test -broadcast "$STELE_WALLET"
}
submit_receipt
gnokey query vm/qeval -remote "$STELE_RPC" \
  -data "$STELE_REALM.Receipts($CAPTURE_ID, 0, 10)"
```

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
