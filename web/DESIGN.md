# Stele web design

Stele keeps a public record on gno.land of what a page or a post said, so the site has one job: make people see a deletion that doesn't erase anything. Everything else stays quiet so that moment lands.

## The hero

The first screen is a single sentence set very large. A caret deletes it from the end, letter by letter, the way an author deletes a post. Each deleted letter stays behind as an outline: carved, not gone. When the third witness signs, a thin light passes over the carved text once, and a badge says where it now lives: "Carved on gno.land". Then the next example starts.

It is type and timing only. No glow, no particles, no 3D. With reduced motion, the final state shows at once.

## Color

Pure black, greys, one accent. Status colors only appear on statuses.

| Token | Value | Role |
|---|---|---|
| `--bg` | `#000` | Page |
| `--bg-1` | `#0a0a0a` | Product surfaces: console, feed, inputs |
| `--bg-2` | `#111` | Selected tab, small buttons |
| `--line` | `#1f1f1f` | Rules and borders |
| `--line-2` | `#2e2e2e` | Control borders, empty marks |
| `--text` | `#ededed` | Main text, primary button |
| `--text-2` | `#a1a1a1` | Secondary text |
| `--text-3` | `#8a8a8a` | Labels, captions, timestamps |
| `--accent` | `#3e8bff` | The only accent: signed, certified, gno.land, focus |
| `--bad` | `#ff6166` | Deleted, account gone, failed fetch |
| amber `#f5a524` | | Rewritten page (feed only) |
| green `#3ecf8e` | | Live post, added line in a diff |

## Typography

| Family | Role |
|---|---|
| Instrument Sans | Everything. Headings at weight 500 with tight tracking (−0.045 to −0.055 em). |
| IBM Plex Mono | Real data only: timestamps, hashes, realm paths, commands. |

Sizes: hero sentence up to 132 px, h1 68 px, h2 52 px, lead 19 px, body 16 px, small 13 px. No all-caps labels and no small headers above titles.

## Layout

Content width 1080 px, left-aligned. Two 1 px guide lines frame the hero. Sections are 160 px apart (112 px on mobile). Product surfaces use 12 px radius; diagrams sit in square cells divided by 1 px rules.

## Components

- **Capture field:** pill with the button inside. Submitting validates the link and replays the console with it.
- **Console:** what the witnesses do, line by line, with a receipt bar (status, witnesses, hash, window). It starts when it scrolls into view and is labeled "Simulation" until captures go live.
- **Feed:** filterable list of receipts. Deleted text is struck through; a rewritten page shows a two-line diff.
- **Witness marks:** five 6 × 14 px bars, accent when signed.
- **Step diagrams:** four SVGs drawn in code. Wires draw in when the section enters the view.
- **Footer:** "STELE" set huge as an outline, the same carved look as the hero.

## Pages

| Page | What it is for |
|---|---|
| `/` | The hero, how a receipt is made, the feed, a capture console, ways to take part |
| `/receipts/[id]` | One receipt: what was said, its history, every signature, hash, IPFS CID, share card for X |
| `/feed` | Every deletion and rewrite, filterable |
| `/watchlists` | Public lists, and a form to create and fund one |
| `/witnesses` | Who signs, their record, and how to become a witness |
| `/verify` | How to check a receipt without trusting the site |

Every page links to the same object on gnoweb. While the realm isn't live, each page carries a "Demo" note, and forms end on the exact realm call Adena would ask to sign instead of sending anything.

## Honesty rules

Every example account, page and post is made up and says so. Nothing on the site claims a capture happened when it didn't. Witnesses are run by the team for the demo, and every receipt page says it.
