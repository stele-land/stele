# T10 · Gate G1 analysis

**Question:** do independent fetches of the same real page give the same normalized text, so that 3 of 5 witnesses can agree on it?

**Decision: yes. We keep the full normalized text** (G1 threshold: at least 80 % of pages with the same text on every run).

## Protocol

- 61 sources frozen in `sources.lock.csv`: 20 terms of service (Open Terms Archive declarations), 15 news articles, 26 recent posts from 13 X accounts.
- 6 runs on 2 connections: home Wi-Fi (`wifi-1..3`) and 5G (`5g-1..3`), about 10 minutes apart, between 06:19 and 07:06 (Paris) on 2026-12-15.
- Every run fetched every source from scratch. `report.md` has the per-page patterns.

## Results

| Kind | Pages | Same text on all 6 runs | Same raw bytes |
|---|---|---|---|
| Terms of service | 20 | 20 (100 %) | 9 (45 %) |
| Articles | 15 | 15 (100 %) | 2 (13 %) |
| X posts | 26 | 25 (96 %) | 2 (8 %) |
| **All** | **61** | **60 (98 %)** | **13 (21 %)** |

The only page that differs is not unstable: **BFMTV deleted that post during the runs.** It had the same text in the first 4 runs, then X answered with a tombstone ("This post was deleted by the post author.") at 06:55 and 07:05. Every page that was still online gave the same text on every run.

Raw bytes are identical for only 21 % of pages, so a quorum on raw bytes (contract v1) could never work. That is why contract v2 signs only the normalized text.

## What the runs showed

1. **A real deletion, caught live.** It also showed that X does not answer `404` for a deleted post: it answers `200` with a `TweetTombstone`. I fixed the X connector (#9) and the contract (#5) to certify it.
2. **Long X posts are truncated by syndication.** 7 of the 26 posts are over 280 characters, and syndication only returns their beginning. `witness/normalize` takes their full text from FxTwitter and accepts it only if it starts with what X serves (#8).
3. **`t.co` links depend on the source.** The same link gets a different `t.co` code, or `http` instead of `https`, depending on where the post is read. The shipped rules expand links and drop media links. With these rules, measured on the same 6 runs, the 25 posts still online give the same text on every run, and the deleted one is detected as deleted.
4. **Edited posts keep their old text under their original id** (`isStaleEdit`). The connector follows `edit_control` to the latest version.
5. **2 articles are paywalled** (The Verge, Le Figaro). Their public part is stable; receipts can only certify what a non-subscriber sees.

## Limits

- **Short time window.** All runs happened within 47 minutes. I haven't measured stability over a day or more yet; a run the next day would answer that.
- **Home connections only.** Datacenter IPs (cloud witnesses) may get different pages or be blocked. This is tested at G2, with the first real receipt.
- **Rotating blocks.** In an earlier trial with another sample, one article (Numerama) differed because of a rotating promotion block. It didn't happen in these runs, but pages like that can still break the quorum. The contract requires dropping such blocks.
- **FxTwitter** answers about one call in two. Witnesses retry, and a witness without a confirmed text doesn't sign.
