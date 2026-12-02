# Stele

Public memory for what gets deleted. Independent witnesses certify together what a web page said, and the proof stays on gno.land even after the author deletes it.

> Work in progress for the Gnome Tavern hackathon.

## Repository layout

| Path | Content |
|---|---|
| `realm/` | Gno packages: `p/attest`, `p/receipt`, `r/stele` |
| `witness/` | Witness bot (Go) |
| `web/` | Website (Next.js) |
| `dev/` | Local environment and end-to-end scenarios |
| `docs/` | Interface contract and documentation |

## Run the tests

```bash
(cd realm && gno test ./...)
(cd witness && go test ./...)
```

## Deploy the realm skeleton to Onyx

Use the [Onyx Gno release](https://github.com/gnolang/gno/releases/tag/v1.8.0-rc.1)
for the commands below. Before running `gno test`, download or check out the
sources for the same tag and export `GNOROOT` with the absolute path to that
source tree. Gno reads its standard library from `$GNOROOT/gnovm/stdlibs`,
including when you use a prebuilt CLI. Fund your deployment account with test
GNOT from the [faucet](https://faucet.gno.land/) before submitting a transaction.

From the repository root, set `DEPLOYER_KEY` to your `gnokey` account name and
`DEPLOYER_ADDRESS` to its public `g1…` address. The skeleton uses a versioned
path in the deployer's address-based namespace. Keep the module path in the
repository as defined by the project.

```bash
ONYX_RPC=https://rpc.onyx.testnets.gno.land:443
PKGPATH="gno.land/r/${DEPLOYER_ADDRESS:?set DEPLOYER_ADDRESS}/stele/v0"
PKGDIR=$(mktemp -d)
cp realm/r/stele/stele.gno realm/r/stele/stele_test.gno "$PKGDIR/"
sed "s|^module = .*|module = \"$PKGPATH\"|" \
  realm/r/stele/gnomod.toml > "$PKGDIR/gnomod.toml"
(cd "$PKGDIR" && gno test .)
```

After the test passes, remove the test file from the upload directory and
submit the package. Use `-simulate only` on the same command for a dry run.
Onyx simulation checks transaction acceptance. Run the local test to check
the code.

```bash
rm "$PKGDIR/stele_test.gno"
gnokey maketx addpkg -pkgpath "$PKGPATH" -pkgdir "$PKGDIR" \
  -chainid onyx-1 -remote "$ONYX_RPC" -broadcast \
  -max-deposit 50000000ugnot -gas-fee 20000ugnot -gas-wanted 10000000 \
  "${DEPLOYER_KEY:?set DEPLOYER_KEY}"
```

Onyx parks new packages until its approver enables them. Check the package
status and wait for `live`, then open the URL from the last command and
check that gnoweb shows the heading **Stele**. Use the
[Onyx package approval service](https://gpas.latest.testnets.gno.land/) to
look up the exact package path if approval stays pending.

```bash
gnokey query vm/qpkgmeta_json -data "$PKGPATH" -remote "$ONYX_RPC"
gnokey query vm/qrender -data "$PKGPATH:" -remote "$ONYX_RPC"
printf 'https://onyx.testnets.gno.land/%s\n' "${PKGPATH#gno.land/}"
```

The T05 deployment was submitted at block `1577942` and became live at
block `1577951`, about 31 seconds later. The package serves the minimal
`Render()` on [Onyx gnoweb](https://onyx.testnets.gno.land/r/g1k69mdwy5cnrxaqwqfkzp7rednzef4x5ccfalv0/stele/v0).
The `addpkg` transaction hash is
`d7a59b267fde07dfa0eb72363c2d3759c8a680d97d26b7910449a49e7cdf1bb4`.
