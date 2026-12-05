# Half-Life

What happened next, on Solana.

Half-Life keeps the count of what happened after something was listed, launched or named on Solana:

- **Lists.** It saves CoinGecko's and GeckoTerminal's trending, most-searched, gainers, losers and new-pool lists every 15 minutes. It checks each token's price 1 hour, 6 hours and a day after it first appeared, beside random tokens of the same kind for comparison. Each day's lists get a fingerprint at 00:05 UTC the next day, written to Solana once the publisher is funded.
- **Launchpads.** Of the new tokens made on each Solana launchpad, how many are still trading after an hour, a day, 3 days and a week? Tokens are picked by when they were launched, so the ones that die are counted too. "Still trading" means the token's pool still holds $5,000 or more at a check.
- **Narratives.** Once a day it names groups of coins (CoinGecko categories) that start beating Bitcoin together. Their coins and 3 to 5 warning signs are frozen on the day, and every narrative stays in the record, the ones that did badly too.

Paste any Solana wallet address to see which of its buys were on a list, and which named narratives its coins are in. Nothing is signed, and the address is not kept.

An entry for the CoinGecko and Superteam "Long Tail" hackathon, track: Analytics, Data and Media.

## What is carried and what is new

Half-Life is built on `crypto-research-harness`, a private research system by the same builder, through the shared `longtail-platform` tree (`platform/`).

**Carried from the harness (code written before 1 December 2026):** the code shape for grading a signal source by what happened next, with ranges and a comparison group; the narrative detector's rules; conditions checked in code; one plain sentence per figure.

**No data from the harness is in this repository or in the running app.** Every list, launch, outcome and narrative call was collected by Half-Life itself: launches from 2 December, trending lists from 4 December, narrative calls from 5 December 2026. Each page states the date its record starts. Baselines for narratives (each coin's price, market value and volume history) come from CoinGecko's history endpoints and are labelled where shown.

**Built from 1 December (the hackathon entry):** the launch sampler and life tables; saving CoinGecko's trending lists every 15 minutes; follow-up readings at 1, 6 and 24 hours and the comparison group; the report card; narrative calls with members frozen on the day and their record; the Solana view; the wallet paste; weekly editions and the daily record on Solana; every page.

## Pages

Lists (`/`, and `/list/<id>` for one list), Launchpads (`/launchpads`, `/launchpad/<id>`), Narratives (`/narratives`, `/narratives/<id>`, and `?view=solana` for GeckoTerminal's Solana token groups), a pasted wallet (`/wallet/<address>`), Weekly editions (`/editions`, `/editions/<id>`, where your browser can verify a sealed edition against Solana), How it works (`/method`) and a tour (`/guide`). The HTTP API answers under `/api/`.

## Run it

You need Docker with Compose.

```
cp .env.example .env
docker compose up
```

Open `http://localhost:8802` in a browser for the reader's pages; the HTTP API answers on the same address under `/api/` (set `HALFLIFE_PORT` to change the port). Only this machine can reach it, and Postgres is never published.

With no CoinGecko key, Half-Life shows one setup page naming the keys it needs, and calls nothing. Add the key and it starts collecting by itself within a minute; the report card fills in as lists age.

To collect live, put a CoinGecko Pro key (Analyst plan or above) in the keys folder:

```
echo '<YOUR_API_KEY>' > data/keys/coingecko_api_key
```

The running copy notices the key within a minute and switches to live collection. No rebuild or restart is needed.

Everything scheduled runs inside the containers. That covers sampling, readings, the weekly edition and its memo, and database dumps. No script or `make` target is needed to run the app.

## Keys

Keys live in the keys folder, `KEYS_DIR` (default `./data/keys`). Each file holds one value and is named after the key. A key may also be set in `.env`; a file wins. An empty file counts as no key. Files are read again before each use, so a key can be added or changed while the app runs.

| File | What it is | Who makes it |
| --- | --- | --- |
| `coingecko_api_key` | CoinGecko Pro key; turns on live collection | You |
| `solana_rpc_url` | Solana RPC for reads and memos (default: public mainnet). It may carry its own key; it is never served or logged | You (optional) |
| `half_life_publisher.json` | The key that signs each edition's memo | Half-Life, on first live start. Its address is in the log; send it a little SOL to pay for memos |
| `halflife_admin_token` | The operator's token (pause collecting for everyone, freeze or anchor an edition, see key usage) | Half-Life, on first start |

Readers never see or give a key. The wallet paste takes a public address only: nothing is signed, and the address is not stored.

Settings in `.env` you may want:

- `HALFLIFE_DAILY_CALLS`: CoinGecko calls a day for the whole app (default 7300). Lower it if your key is shared.
- `HALFLIFE_DOMAIN`: the public name the app is served under. Wallet sign-in works under that name, or on localhost when it is unset.
- `HALFLIFE_AUTO_ANCHOR=false`: freeze editions but do not send their memos.
- `HALFLIFE_CLUSTER`: the cluster memos are written to (default `mainnet-beta`; the RPC must serve it).

## Data

Everything that matters is in `DATA_DIR` (default `./data`, ignored by git). It survives `docker compose down -v` and rebuilds, and two clones never share it.

| Folder | What it holds |
| --- | --- |
| `postgres/` | The database (bundled mode only) |
| `keys/` | The keys above (mode 700) |
| `editions/` | Each edition's files |
| `backups/` | A `pg_dump` each night at `BACKUP_AT` (UTC, default 03:15); the newest `BACKUP_KEEP` (default 7) are kept. It holds wallet addresses from early buys, so keep it private |

### Two database modes

- **Bundled (the default).** Postgres runs in Docker with its data in `DATA_DIR/postgres`. Set `POSTGRES_PASSWORD` in `.env`.
- **Your own Postgres.** Set `COMPOSE_FILE=compose.yaml:compose.db-external.yaml` and `DATABASE_URL` in `.env`. No Postgres container runs and no `postgres/` folder is made; the backup dumps that database.

In both, the app waits up to `DATABASE_WAIT` (default 2m) for the database, applies its migrations, then starts collecting. There is nothing to run by hand.

To back up, copy `DATA_DIR`, or keep the dumps. To restore a dump into a fresh bundled copy (with your own Postgres, run `pg_restore --clean --if-exists -d "$DATABASE_URL" <dump file>`):

```
docker compose up -d db
docker compose exec -T db pg_restore -U halflife -d halflife --clean --if-exists < data/backups/<dump file>
docker compose up -d
```

## How Solana is used

- **The data is Solana's.** Every list, pool, launch and wallet is a Solana one, read through CoinGecko's on-chain API.
- **The record is on Solana.** Each day's lists and narratives, and each weekly edition, get a SHA-256 fingerprint written in a Solana memo, so nobody can change them later without it showing. Memos are signed by the app's own publisher key and need a little SOL; until it is funded, records are kept with status "unsigned" and the pages say none is on Solana yet.
- **Your browser checks it.** One edition's page reads the memo from a public Solana RPC and compares it with the file, with no account and nothing sent to the app.
- **Wallets are only read.** A pasted address is used to read its trades and balances. Nothing is signed and no transaction is made.

## Editions and proof on Solana

Each Monday at 00:30 UTC, Half-Life freezes the cohort week whose launches have all reached their 7-day reading. A missed Monday is frozen the next day. One data file holds the week's Launchpads, Lists and Narratives, so its one SHA-256 fingerprint seals all three. Beside it:

- `life-tables.csv`;
- `lists.csv`, each list's tokens that week and what they did a day later, with the comparison group;
- `narratives.csv`, every named narrative and where it stood on the week's last day;
- `launches.csv.gz`, with each launch's mint, first pool, state and reserve at each age;
- `sources.txt`, the fingerprints of the CoinGecko answers it was counted from;
- `manifest.json`.

Each day's lists and narratives are also written to a record file at 00:05 UTC the next day, and its fingerprint goes in a memo of its own.

The fingerprint goes to Solana in a memo signed by the publisher key. Anyone can download the data file, recompute its SHA-256 and compare it with the memo. `GET /api/editions/{id}/memo` gives the signature and the signer. If you run a public copy, publish the publisher's address somewhere other than the app (your project page, for example), so readers can check the signer against something the server does not serve.

## How it uses CoinGecko

All market and pool data comes from the CoinGecko API.

| What Half-Life needs | CoinGecko call |
| --- | --- |
| Lists | `/onchain/networks/solana/trending_pools`, `/onchain/pools/trending_search`, `/search/trending`, `/coins/top_gainers_losers`, `/onchain/networks/solana/new_pools`, `/coins/list` |
| Prices after a token was listed, and the comparison group | `/onchain/networks/solana/pools/multi/{addresses}` |
| New pools by time of launch | `/onchain/pools/megafilter` |
| A pool's liquidity and trading at each age | `/onchain/networks/solana/pools/multi/{addresses}` |
| What a token is: name, listing, holders | `/onchain/networks/solana/tokens/{address}/info` |
| Liquidity added and removed (cause of death) | `/onchain/networks/solana/pools/{address}/liquidity_events` |
| Launchpad venues | `/onchain/networks/solana/dexes` |
| Narratives: groups, their coins and the market | `/coins/categories`, `/coins/markets?category=`, `/coins/{id}/market_chart`, `/global`, `/global/market_cap_chart` |
| The Solana view | `/onchain/categories`, `/onchain/categories/{id}/pools` |
| A pasted wallet | `/onchain/networks/solana/wallets/{address}/trades`, `/onchain/wallets/{address}/balances` |
| SOL price and market mood | `/coins/solana/market_chart`, `/global/fear_and_greed_chart` |
| Calls used | `/key` |

Every answer carries the line **Data by CoinGecko API**.

## Developing

`make check` runs gofmt, vet, every test against a throwaway Postgres, and a scan for secrets in what git would publish. `make drill` runs the memo path on a local Solana test validator. Tests make their own made-up data in memory (`core/internal/testdb`). The Go code is in `core/`; the reader's pages are a SvelteKit app in `web/` (`npm run dev` on port 18803 against a core on 18802; `npm run check`, `npm test`), built into the image; `platform/` is a shared kit taken as a git subtree.

## Credits and licence

- Data by CoinGecko API.
- Built from parts of `crypto-research-harness` and its shared platform kit.
- Apache License 2.0; see `LICENSE`.
- Fonts: Source Serif 4, Inter and JetBrains Mono, each under the SIL Open Font License 1.1 (`web/static/fonts/OFL-*.txt`).

Half-Life is a record of what happened. It is not advice.
