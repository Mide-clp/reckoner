# Half-Life

Life tables for Solana token launches.

Half-Life answers one question: of the tokens launched on Solana, how many are still alive after an hour, a day, a week, a month? It picks launches by when they were born, so the dead ones are counted too. It reads each one again at six fixed ages: 1 hour, 6 hours, 24 hours, 3 days, 7 days and 30 days.

An entry for the CoinGecko and Superteam "Long Tail" hackathon, track: Analytics, Data and Media.

**Status, 2 December 2026: this repo holds the plan only.** No code is written and nothing is committed. Building starts on 3 December 2026. The plan says plainly that the Must-have set is 16.0 days of work against 13 working days; see [docs/PLAN.md](docs/PLAN.md).

## What you will be able to do

- Read this week's survival figure in one sentence, with its sample size and its range.
- Compare launchpads (sites where anyone can create a token) by half-life: the age by which half their launches were dead.
- Click any figure and see what was counted and which CoinGecko answers it came from.
- Put a chart in your own article. It updates by itself.
- Cite a frozen weekly edition, and check in your browser that nobody changed it.
- Run the whole thing from one command, with or without a key.

"Alive" means the pool still holds at least the floor you chose ($1,000, $5,000 or $25,000) at that reading. Every term is explained in the glossary in [docs/GUIDE.md](docs/GUIDE.md).

## Run it

Not runnable yet. This is the planned command (F15 One-command run, README and attribution):

```
cp .env.example .env
docker compose up
```

Then open `http://localhost:8802`.

With no key, every page shows a strip, "Reprint. Recorded on <date>.", and nothing calls CoinGecko. To collect live, put your own key in `.env`:

```
COINGECKO_API_KEY=<YOUR_API_KEY>
SOLANA_RPC_URL=<YOUR_RPC_URL>
```

Keys stay in `.env`, which is never committed. No key, wallet address or vendor answer is stored in this repo's documents.

## How it uses CoinGecko

All market and pool data comes from the CoinGecko API. Calls marked (A) need the Analyst plan.

| What Half-Life needs | CoinGecko call |
| --- | --- |
| Newborn pools by time of birth | `/onchain/pools/megafilter` (A) |
| A pool's liquidity and trading at each age | `/onchain/networks/solana/pools/multi/{addresses}`, 50 pools a call |
| What a token is | `/onchain/networks/solana/tokens/{address}/info` |
| Sectors and their value | `/onchain/categories` (A), `/coins/categories` |
| The SOL price | `/coins/solana/market_chart` |
| Calls left | `/key` |

Every page that shows data carries the line **Data by CoinGecko API**. Some of these calls are still to be tried with a real key; they are marked [VERIFY] in the documents and listed in docs/PLAN.md.

## How it uses Solana

- It reads five safety checks from the token's mint (the token's on-chain record) when a launch is born.
- Each week it freezes an edition, computes the SHA-256 fingerprint of the edition's data file, and writes that fingerprint to Solana in a memo (a short note inside a transaction). Anyone can recompute the fingerprint and compare.

Half-Life never trades, never holds funds, and never asks you to connect a wallet.

## Carried from crypto-research-harness

These features exist in the harness today. Half-Life ports them. Each entry names the harness feature it comes from. Details are in [docs/FEATURES.md](docs/FEATURES.md) and [docs/HARNESS-PICKS.md](docs/HARNESS-PICKS.md).

| Feature | Comes from | Priority |
| --- | --- | --- |
| F3 Sampler | Signals and intake | Must have |
| F4 Readings as a pool ages | Token time series | Must have |
| F12 Editions | Point-in-time reads | Must have |
| F24 Download the data | Daily archive | Must have |
| F25 The sentence under every chart | Narration | Must have |
| F29 Sample size and range on every figure | Retro statistics | Must have |
| F30 Guide | Guide and About | Must have |
| F31 Construction drawing | Guide (the drawing itself is new) | Must have |
| F32 App frame | Platform shell | Must have |
| F17 Did the safety checks predict death? | Rug screen and the 24-hour grade | Should have |
| F19 How Half-Life collects | Pipeline screen | Should have |
| F22 Narratives | Themes | Should have |
| F23 Market mood | Market mood in the token series | Should have |
| F26 Runners | Missed runners and the fast lane | Should have |
| F28 Pool page header | Identity and labels | Should have |
| F27 Who buys the survivors | Wallet scores | Nice to have |

## Built from 1 Dec

These features are new. Nothing like them is in the harness.

| Feature | Priority |
| --- | --- |
| F1 CoinGecko connection and call meter | Must have |
| F2 Launchpad map | Must have |
| F6 Life tables | Must have |
| F7 Where every figure comes from | Must have |
| F8 Front page, launchpad page and method page | Must have |
| F10 Embeds | Must have |
| F13 Proof on Solana | Must have |
| F14 Replay mode | Must have |
| F15 One-command run, README and attribution | Must have |
| F16 Public site | Must have |
| F33 Half-Life's own look | Must have |
| F5 Older cohorts on day one | Should have |
| F9 Pool page | Should have |
| F11 Share cards | Should have |
| F18 Cause of death | Should have |
| F20 Static export | Nice to have |
| F21 My bags | Nice to have |

## Documents

| Document | What it holds |
| --- | --- |
| [docs/USE-CASES.md](docs/USE-CASES.md) | Ten use cases, each in the person's own words |
| [docs/FEATURES.md](docs/FEATURES.md) | 33 features: what you can do, how it works, checks, estimates |
| [docs/PLAN.md](docs/PLAN.md) | Estimates against 3 to 15 December 2026, and what to cut first |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Services, data model, routes, screens, loops |
| [docs/HARNESS-PICKS.md](docs/HARNESS-PICKS.md) | What is taken from the harness, with paths |
| [docs/GUIDE.md](docs/GUIDE.md) | The in-app Guide: construction drawing, tour, glossary |
| [docs/DESIGN-LANGUAGE.md](docs/DESIGN-LANGUAGE.md) | Half-Life's look: a printed atlas of populations |
| [docs/FRAMES.md](docs/FRAMES.md) | Index of the 55 frames in `docs/frames/`, and the flow map |

To redraw the frames: `python3 -I docs/frames/tools/draw.py` from the repo root.

## Credits and licences

- Data by CoinGecko API.
- Fonts: Source Serif 4, Source Sans 3 and Source Code Pro, each under the SIL Open Font License 1.1 [VERIFY].
- Built on `crypto-research-harness` and its shared platform kit.

Half-Life is a record of what happened. It is not advice.
