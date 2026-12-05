# Half-Life

How long new Solana tokens survive, by launchpad, every week.

Half-Life answers one question: of the new tokens made on Solana, how many are still trading after an hour, a day, a week? It picks tokens by when they were launched, so the ones that are gone are counted too. It checks each one at fixed ages: 1 hour, 6 hours, 1 day, 3 days and 7 days, and at 30 days once its tokens are that old.

"Still trading" means the token's pool still holds $5,000 or more at a check. A token that falls under that line counts as gone from then on. The full chart can move the line to $1,000 or $25,000, or use the other test, "traded that day": at least one trade in the day before the check.

An entry for the CoinGecko and Superteam "Long Tail" hackathon, track: Analytics, Data and Media.

## Status

Collection, life tables, weekly editions with a fingerprint on Solana, downloads and the HTTP API under `/api/` all run. The reader's pages so far: Lists (`/`, what happened after a token appeared on CoinGecko's trending and new lists, against random tokens), Launchpads (`/launchpads` and `/launchpad/<id>`) and Weekly editions (`/editions` and `/editions/<id>`, where your browser can verify a sealed edition against Solana). Addresses of pages not built yet open Lists.

## Run it

You need Docker with Compose.

```
cp .env.example .env
docker compose up
```

Open `http://localhost:8802` in a browser for the reader's pages; the HTTP API answers on the same address under `/api/` (set `HALFLIFE_PORT` to change the port). Only this machine can reach it, and Postgres is never published.

With no key, Half-Life serves made-up sample data from `fixtures/`, and every page says "Sample data". Nothing calls CoinGecko. (No recording of real data is shipped yet.)

To collect live, put a CoinGecko Pro key (Analyst plan or above) in the keys folder:

```
echo '<YOUR_API_KEY>' > data/keys/coingecko_api_key
```

The running copy notices the key within a minute and switches to live collection. No rebuild or restart is needed.

Everything scheduled runs inside the containers. That covers sampling, readings, the weekly edition and its memo, recordings and database dumps. No script or `make` target is needed to run the app.

## Keys

Keys live in the keys folder, `KEYS_DIR` (default `./data/keys`). Each file holds one value and is named after the key. A key may also be set in `.env`; a file wins. An empty file counts as no key. Files are read again before each use, so a key can be added or changed while the app runs.

| File | What it is | Who makes it |
| --- | --- | --- |
| `coingecko_api_key` | CoinGecko Pro key; turns on live collection | You |
| `solana_rpc_url` | Solana RPC for reads and memos (default: public mainnet). It may carry its own key; it is never served or logged | You (optional) |
| `half_life_publisher.json` | The key that signs each edition's memo | Half-Life, on first live start. Its address is in the log; send it a little SOL to pay for memos |
| `halflife_admin_token` | The operator's token (pause collecting for everyone, freeze or anchor an edition, see key usage) | Half-Life, on first start |

Readers never see or give a key. Signing in, which only Your tokens needs, means signing a short message with a Solana wallet. It is never a transaction and never asks for a private key.

Settings in `.env` you may want:

- `HALFLIFE_DAILY_CALLS`: CoinGecko calls a day for the whole app (default 7300). Lower it if your key is shared.
- `HALFLIFE_DOMAIN`: the public name the app is served under. Wallet sign-in works under that name, or on localhost when it is unset.
- `HALFLIFE_AUTO_ANCHOR=false`: freeze editions but do not send their memos.
- `HALFLIFE_CLUSTER`: the cluster memos are written to (default `mainnet-beta`; the RPC must serve it).

## Data

Everything that matters is in `DATA_DIR` (default `./data`, ignored by git). It survives `docker compose down -v` and rebuilds, and two clones never share it.

| Folder | What it holds |
| --- | --- |
| `postgres/` | The database |
| `keys/` | The keys above (mode 700) |
| `editions/` | Each edition's files |
| `recordings/` | A weekly recording of the live data, with wallets masked |
| `backups/` | A `pg_dump` every 6 hours while collecting live. It holds wallet addresses from early buys, so keep it private. Old dumps are not deleted |

To back up, copy `DATA_DIR`, or keep the dumps. To restore a dump into a fresh copy:

```
docker compose up -d db
docker compose exec -T db pg_restore -U halflife -d halflife --clean --if-exists < data/backups/<dump file>
docker compose up -d
```

## Editions and proof on Solana

Each Monday at 00:30 UTC, Half-Life freezes the cohort week whose launches have all reached their 7-day reading. A missed Monday is frozen the next day. The edition's data file is written with its SHA-256 fingerprint and these files:

- `life-tables.csv`;
- `launches.csv.gz`, with each launch's mint, first pool, state and reserve at each age;
- `sources.txt`, the fingerprints of the CoinGecko answers it was counted from;
- `manifest.json`.

The fingerprint goes to Solana in a memo signed by the publisher key. Anyone can download the data file, recompute its SHA-256 and compare it with the memo. `GET /api/editions/{id}/memo` gives the signature and the signer. If you run a public copy, publish the publisher's address somewhere other than the app (your project page, for example), so readers can check the signer against something the server does not serve.

## How it uses CoinGecko

All market and pool data comes from the CoinGecko API.

| What Half-Life needs | CoinGecko call |
| --- | --- |
| New pools by time of launch | `/onchain/pools/megafilter` |
| A pool's liquidity and trading at each age | `/onchain/networks/solana/pools/multi/{addresses}` |
| What a token is: name, listing, categories, holders | `/onchain/networks/solana/tokens/{address}/info` |
| Liquidity added and removed (cause of death) | `/onchain/networks/solana/pools/{address}/liquidity_events` |
| Early buys | `/onchain/networks/solana/pools/{address}/trades/range` |
| Launchpad venues | `/onchain/networks/solana/dexes` |
| Sectors | `/coins/categories` |
| SOL price and market mood | `/coins/solana/market_chart`, `/global/fear_and_greed_chart` |
| A signed-in reader's own holdings (My bags) | `/onchain/wallets/{address}/balances` |
| Calls used | `/key` |

Every answer carries the line **Data by CoinGecko API**.

## Developing

`make check` runs gofmt, vet, every test against a throwaway Postgres, and a scan for secrets in what git would publish. `make drill` runs the memo path on a local Solana test validator. `make synth` regenerates the synthetic recording. The Go code is in `core/`; the reader's pages are a SvelteKit app in `web/` (`npm run dev` on port 18803 against a core on 18802; `npm run check`, `npm test`), built into the image; `platform/` is a shared kit taken as a git subtree.

## Credits and licence

- Data by CoinGecko API.
- Built from parts of `crypto-research-harness` and its shared platform kit.
- Apache License 2.0; see `LICENSE`.
- Fonts: Source Serif 4, Inter and JetBrains Mono, each under the SIL Open Font License 1.1 (`web/static/fonts/OFL-SourceSerif4.txt`).

Half-Life is a record of what happened. It is not advice.
