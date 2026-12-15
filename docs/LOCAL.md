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
