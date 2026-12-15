# Deploy the Stele packages to Onyx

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

Run from the repository root with an unused realm suffix such as `v0`.
The script stages both packages in a temporary workspace, rewrites both
module paths and the realm imports, and runs Gno tests before submission.
It queries the status of `gno.land/p/$DEPLOYER_ADDRESS/stele/attest`
and processes **one package per invocation**.

1. If attest is absent, simulate and then publish attest using the commands below.
2. If attest is inert, wait for approval. A simulation cannot install the dependency.
3. Once attest is live, verify that it matches the local source and repeat the
   commands to simulate and then publish the realm. The script reuses the live
   package without updating it. Use a fresh realm suffix for later deployments.

```bash
./dev/deploy-onyx.sh v0
./dev/deploy-onyx.sh v0 --broadcast
```

Check the printed target before confirming each transaction. Each broadcast
has its own fee and deposit. For an offline test of the staging and routing
logic, run `bash dev/test-deploy-onyx.sh` with GNOROOT set.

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

After activation, call `AdmitWitness` from the deployer wallet for each
demo key before its owner registers. See [committee rules](CONTRACT.md#receipts).
