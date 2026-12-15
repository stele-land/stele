# Run Stele locally

`make up` starts a local gno.land chain with the Stele realms and an IPFS node, in Docker. Edits under `realm/` reload on the chain within a second.

## Requirements

Docker with Compose v2 and `make`. The first run builds gnodev from source. Later runs reuse the image and start in a few seconds.

## Commands

```bash
make up     # start the chain and IPFS, wait until both are healthy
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

Every port listens on `127.0.0.1` only.

- **gnodev** is built from the gno commit pinned as `GNO_REF` in `.github/workflows/ci.yml`, so the local chain runs the same gno as the tests. Bumping `GNO_REF` builds a new image on the next `make up`.
- **The chain is in memory.** `make down` or a restart starts it again from genesis, with the realms of `realm/` loaded.
- **Empty blocks are on**, one per second, so the block time moves forward without transactions. Capture windows depend on it.
- **IPFS runs offline.** Texts stay on this node and never reach the public network.

## Check that it works

Open <http://127.0.0.1:8888/r/stele/stele>: it shows the realm's Render. Then edit `Render` in `realm/r/stele/stele.gno`, save, and reload the page.
