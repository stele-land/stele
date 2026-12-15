# Deploy the Stele realm skeleton to Onyx

## Prerequisites

- Install `gno` and `gnokey` from the [Onyx Gno release](https://github.com/gnolang/gno/releases/tag/v1.8.0-rc.1).
  Check the [Onyx upgrade history](https://github.com/gnolang/gno/blob/chain/mainnet/misc/deployments/onyx.gno.land/UPGRADES.md)
  when preparing a later deploy.
- Get the source tree for the same tag and export `GNOROOT` with its absolute
  path. `gno test` loads the standard library from `$GNOROOT/gnovm/stdlibs`
  even with prebuilt binaries.
- Set `DEPLOYER_KEY` to your `gnokey` account name and `DEPLOYER_ADDRESS` to
  the matching public `g1…` address. Fund that account with test GNOT from
  the [faucet](https://faucet.gno.land/).

## Deploy and verify

From the repository root, simulate first and then submit using the same
unused version suffix. For subsequent deployments under the same address,
choose a new suffix such as `v1`.

```bash
./dev/deploy-onyx.sh v0
./dev/deploy-onyx.sh v0 --broadcast
```

The realm imports `gno.land/p/stele/attest`. Publish the matching version of
`realm/p/attest` at that path on Onyx before deploying the realm. The script
tests both packages in a temporary workspace and submits only the realm. Onyx
checks the transaction during simulation. The local test checks the Gno code.
Onyx parks a newly submitted package until its approver enables it. Use the
package path printed by the script to check its status and render.

```bash
ONYX_RPC=https://rpc.onyx.testnets.gno.land:443
PKGPATH="gno.land/r/$DEPLOYER_ADDRESS/stele/v0"
gnokey query vm/qpkgmeta_json -data "$PKGPATH" -remote "$ONYX_RPC"
gnokey query vm/qrender -data "$PKGPATH:" -remote "$ONYX_RPC"
```

Once the status is `live`, open the gnoweb URL printed by the script and
check for the **Stele** heading. If approval stays pending, search for the
exact package path in the [Onyx approval service](https://gpas.latest.testnets.gno.land/).

## Namespace and dependencies

The published path is `gno.land/r/<deployer-address>/stele/vN`. The script
updates the module path in the temporary copy. The repository declares
`gno.land/r/stele/stele`. Onyx currently has no registered owner for `stele`,
and the [public registry](https://onyx.testnets.gno.land/r/sys/namereg/v0:stele)
requires `nym-` names with a numeric suffix. An exact `stele` namespace would
require a separate governance decision. Use the actual deployed path when
configuring the witness bot, since it is part of the signed message.

The skeleton has no local package imports. When the realm starts using
`p/attest` or `p/receipt`, publish those packages first and make the staged
realm imports match their Onyx paths. The current script rewrites only the
realm's module path.
