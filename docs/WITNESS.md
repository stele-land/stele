# Run a witness on Onyx v3

The [v3 realm](https://onyx.testnets.gno.land/r/g1k69mdwy5cnrxaqwqfkzp7rednzef4x5ccfalv0/stele/v3)
accepts witness registrations and receipts. Start from the repository root.
Use a funded Onyx wallet in `gnokey` with at least 100 test GNOT for the bond
plus transaction fees. Each operator generates a separate witness key and
keeps that private key on their machine.

```bash
mkdir -p dev/data/onyx-witness
(cd witness && go build -o bin/stele-witness ./cmd/stele-witness)

witness_key=dev/data/onyx-witness/witness.key
if [ ! -e "$witness_key" ]; then
  (umask 077; witness/bin/stele-witness keygen -key "$witness_key" > "${witness_key%.key}.pub")
fi

cat > dev/data/onyx-witness/witness.env <<'EOF'
STELE_CHAIN=onyx-1
STELE_RPC=https://rpc.onyx.testnets.gno.land:443
STELE_REALM=gno.land/r/g1k69mdwy5cnrxaqwqfkzp7rednzef4x5ccfalv0/stele/v3
STELE_KEY=dev/data/onyx-witness/witness.key
STELE_WALLET=REPLACE_WITH_YOUR_GNOKEY_NAME
STELE_OWNER=REPLACE_WITH_YOUR_G1_ADDRESS
STELE_OPERATOR='REPLACE_WITH_YOUR_OPERATOR_NAME'
STELE_LISTEN=127.0.0.1:8080
STELE_COMMITTEE=$(cat "${STELE_KEY%.key}.pub")
STELE_PEERS=''
EOF

source dev/data/onyx-witness/witness.env
cat "${STELE_KEY%.key}.pub"
```

Send the public key shown above to the v3 deployer. The deployer wallet calls
`AdmitWitness` with that 32-byte public key encoded in base64. The v3 deployer
address is `g1k69mdwy5cnrxaqwqfkzp7rednzef4x5ccfalv0`. Use the signing tool
that holds that wallet. For a deployer wallet available through `gnokey`, the
equivalent command is below. Set `NEW_WITNESS_PUBKEY_HEX` to the operator's
64-character public key and `DEPLOYER_KEY` to the deployer wallet's local
`gnokey` name or address.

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

## Check one witness

After registration, run the witness from the repository root:

```bash
source dev/data/onyx-witness/witness.env
witness/bin/stele-witness run --dry-run -key "$STELE_KEY" -chain "$STELE_CHAIN" \
  -realm "$STELE_REALM" -rpc "$STELE_RPC" -listen "$STELE_LISTEN" \
  -committee "$STELE_COMMITTEE" -peers "$STELE_PEERS"
```

The example config loads the local public key as the committee. The witness
polls captures and signs and serves its attestations. A committee smaller
than three cannot produce a receipt, and the witness reports this at startup.

## Certify a capture with three witnesses

Repeat key creation, admission and registration on two more machines. Use
a distinct operator name and key for each. Replace the single-key
`STELE_COMMITTEE` value on all three machines with the same three
comma-separated hexadecimal public keys.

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

The new capture opens at the next five-minute boundary. An uncertified
one-time capture retries hourly for up to 24 hours. Three witnesses must
sign the same digest for the same window. Broadcast the receipt before the
end of the following five-minute window.

The witness prints a `SubmitReceipt` JSON line once it collects three valid
signatures. Copy that one line to `receipt-call.json` on the machine that
will submit it. Run the following in Bash with `jq` installed. Set
`CAPTURE_ID` to the ID returned by `Capture`.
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
