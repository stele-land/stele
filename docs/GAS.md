# T14 · Gas for three witness signatures

**Keep k = 3 of 5 for the demo.** A successful three-signature quorum costs
about 280,000 gas in the local VM. This measurement gives us no reason to
lower the threshold. It covers signature verification and active membership
checks only. Revisit the decision after simulating a complete receipt on Onyx.

## Reproduce

From the repository root with Gno and Python 3.8+ installed, run

```sh
make gas
```

The command runs `gno test -v -run '^TestGas' ./r/stele` from `realm/`.
It fails if a test fails, a measurement is missing, or the two increments
disagree or are nonpositive. CI prints the same report in the Gno tests job.

On 2026-12-15 we built the [CI revision](../.github/workflows/ci.yml)
`9f436b731621c782895e81897f33e265d73afef0` locally and reproduced the
same totals as Gno `a9d308e52cfb7935e4462b68a004b83edfc394f3` using
Stele verification code from `9f78283`. Other VM versions may charge differently.

| Test family | 1 iteration | 2 iterations | 3 iterations | Gas per additional iteration |
| --- | ---: | ---: | ---: | ---: |
| TestGasEd | 13,421,347 | 13,609,223 | 13,797,099 | 187,876 |
| TestGasQuorum | 13,531,360 | 13,811,849 | 14,092,338 | 280,489 |

Subtract adjacent totals within each row. Both differences agree. This
removes fixture decoding, registry setup and cleanup, digest construction
and first-use costs. The remaining estimate includes loop and assertion
overhead. Raw totals may change when running the full test suite.

Each Ed iteration verifies three signatures over the deleted receipt in
[the v2 test vectors](CONTRACT.md#test-vector). Each quorum iteration
checks the same three signatures in a 288-byte bundle against five active
keys, including decoding, duplicate detection and registry lookups.
The quorum figure already includes the signature checks.

## Onyx fee estimate

Query the current network price before using these figures.

```sh
gnokey query auth/gasprice -remote https://rpc.onyx.testnets.gno.land:443
```

On 2026-12-15 Onyx returned 1 ugnot per 1,000 gas. At that rate, rounding
each estimate up to whole ugnot gives 188 ugnot (0.000188 GNOT) for the
three checks or 281 ugnot (0.000281 GNOT) for the quorum.

No fee was paid. A full transaction also incurs transaction processing,
receipt validation, hashing and storage costs. The 10,000,000 gas requested
by the deployment script applies to package publication. Before setting a
receipt fee, simulate SubmitReceipt with three valid signatures on Onyx
and record gas used, gas requested and the quoted fee separately.
