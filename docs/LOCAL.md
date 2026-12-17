# Run Stele locally

`make up` starts a local gno.land chain with the Stele realms, an IPFS node and a fake internet for the scenarios, in Docker. Edits under `realm/` reload on the chain within a second.

## Requirements

Docker with Compose v2 and `make`. The first run builds gnodev from source. Later runs reuse the image and start in a few seconds.

## Commands

```bash
make up     # build and start everything, wait until it is healthy
make logs   # follow the logs
make down   # stop and delete everything, including IPFS data
```

## What runs

| Service | Address | Content |
|---|---|---|
| Chain RPC | `http://127.0.0.1:26657` | gnodev, chain ID `dev` |
| gnoweb | `http://127.0.0.1:8888` | Realm pages, for example `/r/stele/stele` |
| IPFS API | `http://127.0.0.1:5001` | Kubo v0.43.2, offline |
| IPFS gateway | `http://127.0.0.1:8080` | Read texts with `?format=raw` |
| Fixtures | `http://127.0.0.1:8095` | The fake internet, below |

Every port listens on `127.0.0.1` only.

- **gnodev** is built from the gno commit pinned as `GNO_REF` in `.github/workflows/ci.yml`, so the local chain runs the same gno as the tests. Bumping `GNO_REF` builds a new image on the next `make up`.
- **The chain is in memory.** `make down` or a restart starts it again from genesis, with the realms of `realm/` loaded.
- **Empty blocks are on**, one per second, so the block time moves forward without transactions. Capture windows depend on it.
- **IPFS runs offline.** Texts stay on this node and never reach the public network.

## Check that it works

Open <http://127.0.0.1:8888/r/stele/stele>: it shows the realm's Render. Then edit `Render` in `realm/r/stele/stele.gno`, save, and reload the page.

## The fake internet

The fixtures server answers any GET with the answer you set for its path: a page, an X answer, a deletion, a blocked robot. Witnesses reach it at `http://fixtures:8095` inside Docker; set the X connector's syndication and FxTwitter URLs to a path on it.

```bash
F=http://127.0.0.1:8095/_fixtures

# A page, then the same page modified, then deleted
curl -X POST $F -d '{"path":"/news/prices","headers":{"Content-Type":"text/html"},"body":"<p>We will never raise prices.</p>"}'
curl -X POST $F -d '{"path":"/news/prices","headers":{"Content-Type":"text/html"},"body":"<p>Prices will rise.</p>"}'
curl -X POST $F -d '{"path":"/news/prices","status":410,"body":""}'

# Only the witness running as service w3 sees another version; w4 is blocked
curl -X POST $F -d '{"path":"/news/prices","for":"w3","body":"<p>Another version.</p>"}'
curl -X POST $F -d '{"path":"/news/prices","for":"w4","status":403,"body":"Are you a robot?"}'

curl $F               # list the fixtures
curl -X DELETE $F     # remove them all
```

- `status` defaults to `200`. A path that has no fixture answers `404`.
- A query in `path` must be part of the request query, and other parameters are ignored: `/synd/tweet-result?id=10` answers X syndication requests for post 10 whatever their `lang` and `token`. The fixture with the most matching parameters wins, and two left equal answer `500` rather than a silent pick.
- `for` takes a service name or an IP address, resolved when the fixture is set, so the service must be running: until then the fixture is refused with `400`. A fixture for one witness wins over one for all.

## Run the scenarios

`make scenarios` runs the eight end-to-end scenarios against the stack started by `make up`, in about 30 minutes, and exits with `0` only if all of them pass. `make scenarios-quick` runs `normal`, `disagreement`, `two-off`, `cheat` and `reverify` in about 10 minutes. `make scenario NAME=normal` runs one.

| Name | What it shows |
|---|---|
| `normal` | The committee certifies a page, and the escrow pays the witnesses who signed. |
| `two-off` | With `w4` and `w5` stopped, the three left still certify. |
| `three-off` | With three witnesses stopped there is no receipt, and the escrow stays held for its refund. |
| `modified` | A watchlist page changes before its next check: a new receipt, a `modified` change in `Changes` and on the `changes` page, and the diff between the two certified texts. |
| `deleted` | A watchlist page answers `410`: the deletion is certified and listed in `Changes` and on the `changes` page, and the earlier text stays readable. |
| `disagreement` | `w4` and `w5` see another version: the receipt is certified by the others, and their two dissents are recorded and shown. |
| `cheat` | `w-cheat` signs a second version with `w5`'s key. Once a receipt carries `w5`'s honest signature, the two signatures are reported, `w5` is slashed, and its witness page shows it. |
| `reverify` | `docs/verify.py` checks a receipt from the chain alone and finds the same text hash. |

The local witnesses only print the calls they would make. The script reads them from the witness logs and broadcasts them as `test1`, the local deployer, so it needs `gnokey` built from the gno commit in `GNO_REF` (`make -C gno.land install.gnokey` in a gno checkout), or its path in `GNOKEY`. `reverify` needs OpenSSL 3 or later, or its path in `OPENSSL` (see [VERIFY.md](VERIFY.md)).

- **Timing.** Captures are checked in 5-minute windows, and a deletion is confirmed 600 s after it is seen. On the local chain, chain ID `dev`, a watchlist may be checked every 5 minutes instead of every hour, so the scenarios don't wait for the hour. Scenarios that need the same witnesses run together, and `two-off` and `three-off` never stop a witness that another scenario still needs.
- **`cheat` reports last.** It certifies `w5`'s receipt with the first scenarios, and sends the report at the end, because it slashes `w5` for good: run `make down && make up` before running it again, or any scenario that needs five witnesses.
- `python3 -m unittest dev/scenarios_test.py` tests the script's own scheduling without a stack.
- `three-off` doesn't wait 24 hours for the refund. It checks that the escrow is still held and that `RefundCapture` refuses to pay early; `realm/r/stele/settle_test.gno` covers the refund itself.
