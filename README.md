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

[Live on Onyx testnet](https://onyx.testnets.gno.land/r/g1k69mdwy5cnrxaqwqfkzp7rednzef4x5ccfalv0/stele/v0) · [Deployment guide](docs/DEPLOY.md)
