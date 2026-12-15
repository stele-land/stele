# T09 · Normalization spike report

Normalization version: `spike-0`. Runs (in pattern order): `5g-1`, `5g-2`, `5g-3`, `wifi-1`, `wifi-2`, `wifi-3`.

- **Same text**: every run succeeded and gave the same text hash (the G1 metric).
- **Quorum**: at least 4 of 6 runs share one text hash (like 3 of 5 witnesses).
- **Same raw**: the raw response bytes were identical in every run. Contract v1 signs rawHash and cid, so its quorum needs this too.
- **Same alt**: the second path (RSS item for articles, oEmbed for X) gave the same hash in every run.

## Summary

| Kind | Pages | Same text | Quorum | Same raw | Same alt |
|---|---|---|---|---|---|
| ota | 20 | 20/20 (100 %) | 20/20 (100 %) | 9/20 (45 %) | n/a |
| article | 15 | 15/15 (100 %) | 15/15 (100 %) | 2/15 (13 %) | 15/15 (100 %) |
| x | 26 | 25/26 (96 %) | 26/26 (100 %) | 2/26 (8 %) | 25/26 (96 %) |
| **all** | 61 | **60/61 (98 %)** | 61/61 (100 %) | 13/61 (21 %) | |

**Gate G1 (raw reading, to confirm in T10):** ✅ ≥ 80 %: keep the full normalized text.

## Per page

Pattern: one letter per run, same letter = same text hash, `-` = failed, `x` = the run fetched another URL under this id.

| Page | Kind | Pattern | Same text | Quorum | Same raw | Same alt |
|---|---|---|---|---|---|---|
| tos-airbnb | ota | `AAAAAA` | yes | yes | no | n/a |
| tos-bluesky | ota | `AAAAAA` | yes | yes | yes | n/a |
| tos-brave | ota | `AAAAAA` | yes | yes | yes | n/a |
| tos-discord | ota | `AAAAAA` | yes | yes | no | n/a |
| tos-duckduckgo | ota | `AAAAAA` | yes | yes | yes | n/a |
| tos-github | ota | `AAAAAA` | yes | yes | no | n/a |
| tos-huggingface | ota | `AAAAAA` | yes | yes | no | n/a |
| tos-linkedin | ota | `AAAAAA` | yes | yes | no | n/a |
| tos-mozilla | ota | `AAAAAA` | yes | yes | yes | n/a |
| tos-netflix | ota | `AAAAAA` | yes | yes | no | n/a |
| tos-pinterest | ota | `AAAAAA` | yes | yes | yes | n/a |
| tos-protonmail | ota | `AAAAAA` | yes | yes | yes | n/a |
| tos-tinder | ota | `AAAAAA` | yes | yes | yes | n/a |
| tos-reddit | ota | `AAAAAA` | yes | yes | yes | n/a |
| tos-signal | ota | `AAAAAA` | yes | yes | no | n/a |
| tos-spotify | ota | `AAAAAA` | yes | yes | no | n/a |
| tos-steam | ota | `AAAAAA` | yes | yes | no | n/a |
| tos-telegram | ota | `AAAAAA` | yes | yes | no | n/a |
| tos-tumblr | ota | `AAAAAA` | yes | yes | no | n/a |
| tos-wikipedia | ota | `AAAAAA` | yes | yes | yes | n/a |
| art-bbc | article | `AAAAAA` | yes | yes | no | yes |
| art-npr | article | `AAAAAA` | yes | yes | no | yes |
| art-aljazeera | article | `AAAAAA` | yes | yes | no | yes |
| art-cbs | article | `AAAAAA` | yes | yes | no | yes |
| art-arstechnica | article | `AAAAAA` | yes | yes | no | yes |
| art-verge | article | `AAAAAA` | yes | yes | no | yes |
| art-techcrunch | article | `AAAAAA` | yes | yes | no | yes |
| art-wired | article | `AAAAAA` | yes | yes | no | yes |
| art-engadget | article | `AAAAAA` | yes | yes | yes | yes |
| art-20minutes | article | `AAAAAA` | yes | yes | no | yes |
| art-figaro | article | `AAAAAA` | yes | yes | no | yes |
| art-numerama | article | `AAAAAA` | yes | yes | no | yes |
| art-bfmtv | article | `AAAAAA` | yes | yes | no | yes |
| art-conversation | article | `AAAAAA` | yes | yes | yes | yes |
| art-sciencesetavenir | article | `AAAAAA` | yes | yes | no | yes |
| x-afp-1 | x | `AAAAAA` | yes | yes | no | yes |
| x-afp-2 | x | `AAAAAA` | yes | yes | no | yes |
| x-franceinfo-1 | x | `AAAAAA` | yes | yes | yes | yes |
| x-franceinfo-2 | x | `AAAAAA` | yes | yes | yes | yes |
| x-bfmtv-1 | x | `AAAAAA` | yes | yes | no | yes |
| x-bfmtv-2 | x | `AAAA--` | no | yes | no | no |
| x-20minutes-1 | x | `AAAAAA` | yes | yes | no | yes |
| x-20minutes-2 | x | `AAAAAA` | yes | yes | no | yes |
| x-leparisien-1 | x | `AAAAAA` | yes | yes | no | yes |
| x-leparisien-2 | x | `AAAAAA` | yes | yes | no | yes |
| x-bbcbreaking-1 | x | `AAAAAA` | yes | yes | no | yes |
| x-bbcbreaking-2 | x | `AAAAAA` | yes | yes | no | yes |
| x-nytimes-1 | x | `AAAAAA` | yes | yes | no | yes |
| x-nytimes-2 | x | `AAAAAA` | yes | yes | no | yes |
| x-emmanuelmacron-1 | x | `AAAAAA` | yes | yes | no | yes |
| x-emmanuelmacron-2 | x | `AAAAAA` | yes | yes | no | yes |
| x-elysee-1 | x | `AAAAAA` | yes | yes | no | yes |
| x-elysee-2 | x | `AAAAAA` | yes | yes | no | yes |
| x-nasa-1 | x | `AAAAAA` | yes | yes | no | yes |
| x-nasa-2 | x | `AAAAAA` | yes | yes | no | yes |
| x-openai-1 | x | `AAAAAA` | yes | yes | no | yes |
| x-openai-2 | x | `AAAAAA` | yes | yes | no | yes |
| x-spacex-1 | x | `AAAAAA` | yes | yes | no | yes |
| x-spacex-2 | x | `AAAAAA` | yes | yes | no | yes |
| x-gnoland-1 | x | `AAAAAA` | yes | yes | no | yes |
| x-gnoland-2 | x | `AAAAAA` | yes | yes | no | yes |

## Paywalled articles

2 page(s) declare `isAccessibleForFree: false`: only the public part was certified (art-verge, art-figaro).

## Divergences

First difference between the two most common versions.

### x-bfmtv-2 (BFMTV)

- error wifi-2: not a public post: TweetTombstone
- error wifi-3: not a public post: TweetTombstone

