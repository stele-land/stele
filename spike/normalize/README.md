# Normalization spike (T09)

Question for gate G1: **do independent fetches of the same real page give the same normalized text hash?**
If not, five witnesses can never reach a 3-of-5 quorum on it.

The spike fetches 61 real pages several times, from two network connections (65 planned:
discovery skipped 2 of the 15 X accounts in the frozen run),
and compares the hashes:

| Kind | Pages | Extraction |
|---|---|---|
| `ota` | 20 terms of service | [Open Terms Archive](https://opentermsarchive.org) declaration (`fetch`, `select`, `remove`) |
| `article` | 15 news articles | Main-text extractor ([go-readability](https://codeberg.org/readeck/go-readability) v2.1.3), plus the RSS item as a second path |
| `xaccount` | 15 followed X accounts, 2 latest posts each | Discovery through free public timelines (FxTwitter, then X's syndication timeline), then each post through the syndication endpoint (`cdn.syndication.twimg.com/tweet-result`), plus oEmbed as a second path |

Normalization follows `docs/CONTRACT.md`: UTF-8 NFC, whitespace collapsed to single spaces.
Block elements (`p`, `div`, `li`, headings…) are separated by a space, and `script`, `style`,
`noscript`, `template`, `svg` and `iframe` are ignored.

## Run it

```bash
go test ./...                 # unit tests, including the contract text hash
go run . pick                 # freeze article and post URLs into sources.lock.csv (once)
go run . run -label wifi-1    # one fetch of every page, saved in out/wifi-1/
go run . report               # compare every run in out/, write report.md
```

Labels are `connection-number`: runs with the same prefix count as the same connection.
The protocol used for G1 is 3 runs on each of 2 connections (`wifi-1..3`, `5g-1..3`),
all from the same `sources.lock.csv`, within about one hour.

The G1 decision and what the runs showed are in [ANALYSIS.md](ANALYSIS.md).

## Reading the report

- **Same text**: every run succeeded and gave the same text hash. This is the G1 metric.
- **Quorum**: at least 60 % of the runs share one hash (3 of 5 witnesses).
- **Same raw**: the raw response bytes were identical in every run.
- **Same alt**: the second path (RSS item or oEmbed) was stable too.
- **Paywalled articles**: pages that declare `isAccessibleForFree: false` (schema.org).
  Only their public part can be certified.
- **Pattern**: one letter per run, same letter = same hash, `-` = failed.

The `Divergences` section shows the first difference between the two most common versions of each page.

## Following X accounts without a paid API

Witnesses follow accounts, not single posts. No paid API is used:

1. **Discovery** lists the latest original posts of an account (no reposts, no replies).
   It is not trusted: it only proposes post URLs. FxTwitter's public timeline
   (`api.fxtwitter.com/2/profile/<handle>/statuses`) answers about one call in two,
   so it is retried; X's own embedded timeline is tried next but mostly answers 429.
   If an account is skipped, run `pick` again later.
2. **Capture** is done by every witness on its own, through X's syndication endpoint,
   which needs no key. This is the part the quorum certifies.

## Scope and limits

- Only hashes are committed (`out/*/results.csv`). Raw answers and extracted texts stay local: they belong to their publishers.
- The witness uses `witness/normalize`, which supersedes this spike for X posts: it expands `t.co` links, drops media links and reads the full text of long posts (over 280 characters), which syndication truncates. The X numbers in the report were measured with the spike's rules.

- No JavaScript rendering: declarations that need `executeClientScripts` or JS `filters` were left out.
- Only 2 home connections: datacenter IPs (Oracle, Google Cloud, GitHub Actions) are tested later, at G2.
- The 20 declarations in `declarations/` are copied from
  [OpenTermsArchive/contrib-declarations](https://github.com/OpenTermsArchive/contrib-declarations) (EUPL-1.2); see `declarations/SOURCE`.
  Qwant was replaced by Tinder because its declaration points to a page that moved.
